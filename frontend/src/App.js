import React, { useState, useEffect, useCallback } from 'react';
import { loadWasm, isWasmLoaded, generateDummyFlameGraph } from './utils/wasm';
import { useWebSocket } from './utils/websocket';
import { api } from './utils/api';
import SystemMetrics from './components/SystemMetrics';
import ProcessList from './components/ProcessList';
import FlameGraph from './components/FlameGraph';
import Heatmap from './components/Heatmap';
import TimeRangeSelector from './components/TimeRangeSelector';

const LOST_WARNING_THRESHOLD = 10;
const LOST_CRITICAL_THRESHOLD = 100;

export default function App() {
  const [wasmLoaded, setWasmLoaded] = useState(false);
  const [wasmError, setWasmError] = useState(null);
  const [selectedProcess, setSelectedProcess] = useState(null);
  const [history, setHistory] = useState([]);
  const [heatmapData, setHeatmapData] = useState(null);
  const [timeRange, setTimeRange] = useState({
    start: new Date(Date.now() - 60 * 60 * 1000),
    end: new Date(),
    interval: '1m',
  });
  const [isReplaying, setIsReplaying] = useState(false);
  const [activeTab, setActiveTab] = useState('overview');
  const [showLostWarning, setShowLostWarning] = useState(true);

  const {
    isConnected,
    aggregatedData,
    stackSamples,
    lostSamples,
    totalLost,
    anomalyResult,
    anomalyStacks,
    error: wsError,
    sendMessage,
  } = useWebSocket();

  const [showAnomalyNotification, setShowAnomalyNotification] = useState(true);
  const [lastAnomalyTime, setLastAnomalyTime] = useState(null);
  const [criticalAnomalies, setCriticalAnomalies] = useState([]);

  useEffect(() => {
    if (anomalyResult && anomalyResult.anomalies && anomalyResult.anomalies.length > 0) {
      setLastAnomalyTime(new Date(anomalyResult.timestamp));
      const critical = anomalyResult.anomalies.filter(a => 
        a.severity === 'critical' || a.severity === 'high'
      );
      if (critical.length > 0) {
        setCriticalAnomalies(critical);
        setShowAnomalyNotification(true);
      }
    }
  }, [anomalyResult]);

  useEffect(() => {
    async function initWasm() {
      try {
        await loadWasm();
        setWasmLoaded(true);
        console.log('WASM initialized');
        
        if (isWasmLoaded()) {
          const dummy = generateDummyFlameGraph();
          console.log('Dummy flame graph generated:', dummy);
        }
      } catch (err) {
        console.error('Failed to load WASM:', err);
        setWasmError(err.message);
      }
    }
    initWasm();
  }, []);

  useEffect(() => {
    if (aggregatedData) {
      setHistory(prev => {
        const newHistory = [...prev, {
          time: aggregatedData.timestamp,
          cpu: aggregatedData.total_cpu_usage,
          memory: aggregatedData.total_memory_bytes,
        }];
        return newHistory.slice(-300);
      });
    }
  }, [aggregatedData]);

  useEffect(() => {
    async function fetchHeatmap() {
      try {
        const data = await api.getHeatmapData({
          start: timeRange.start.toISOString(),
          end: timeRange.end.toISOString(),
          interval: timeRange.interval,
        });
        
        if (data && data.length > 0) {
          const heatmapData = {
            data: data.map(d => ({
              cpu: d.cpu,
              time: new Date(d.time).getTime(),
              load: d.load,
            })),
            cpu_count: Math.max(...data.map(d => d.cpu)) + 1,
            time_range: [
              Math.min(...data.map(d => new Date(d.time).getTime())),
              Math.max(...data.map(d => new Date(d.time).getTime())),
            ],
            load_range: [
              Math.min(...data.map(d => d.load)),
              Math.max(...data.map(d => d.load)),
            ],
          };
          setHeatmapData(heatmapData);
        }
      } catch (err) {
        console.error('Failed to fetch heatmap data:', err);
      }
    }

    const interval = setInterval(fetchHeatmap, 5000);
    fetchHeatmap();
    return () => clearInterval(interval);
  }, [timeRange]);

  const handleRangeChange = useCallback((range) => {
    setTimeRange(range);
  }, []);

  const handleReplay = useCallback(async (control) => {
    try {
      if (control.action === 'start') {
        await api.startReplay(control);
        setIsReplaying(true);
      } else {
        await api.stopReplay();
        setIsReplaying(false);
      }
    } catch (err) {
      console.error('Replay control error:', err);
    }
  }, []);

  const handleProcessSelect = useCallback((process) => {
    setSelectedProcess(process);
    sendMessage('request_stack', { tgid: process.tgid });
  }, [sendMessage]);

  const statusColor = isConnected ? 'bg-green-500' : 'bg-red-500';
  const wasmStatusColor = wasmLoaded ? 'bg-green-500' : 'bg-yellow-500';

  const tabs = [
    { id: 'overview', label: 'Overview' },
    { id: 'flamegraph', label: 'Flame Graph' },
    { id: 'heatmap', label: 'CPU Heatmap' },
    { id: 'processes', label: 'All Processes' },
  ];

  return (
    <div className="min-h-screen bg-profiler-dark">
      <header className="bg-profiler-card border-b border-profiler-border px-6 py-4">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-4">
            <h1 className="text-2xl font-bold text-white">
              <span className="text-profiler-accent">eBPF</span> Profiler
            </h1>
            <div className="flex items-center gap-3 text-sm">
              <div className="flex items-center gap-2">
                <span className={`w-2 h-2 rounded-full ${statusColor} ${!isConnected ? 'animate-pulse' : ''}`}></span>
                <span className="text-gray-400">
                  {isConnected ? 'Live' : 'Disconnected'}
                </span>
              </div>
              <div className="flex items-center gap-2">
                <span className={`w-2 h-2 rounded-full ${wasmStatusColor}`}></span>
                <span className="text-gray-400">
                  {wasmLoaded ? 'WASM Ready' : 'WASM Loading...'}
                </span>
              </div>
            </div>
          </div>
          <div className="flex items-center gap-2">
            {wsError && (
              <span className="text-red-400 text-sm px-3 py-1 bg-red-500/10 rounded">
                WS: {wsError}
              </span>
            )}
            {wasmError && (
              <span className="text-yellow-400 text-sm px-3 py-1 bg-yellow-500/10 rounded">
                WASM: {wasmError}
              </span>
            )}
          </div>
        </div>

        <div className="flex gap-2 mt-4">
          {tabs.map((tab) => (
            <button
              key={tab.id}
              onClick={() => setActiveTab(tab.id)}
              className={`px-4 py-2 rounded-t text-sm font-medium transition ${
                activeTab === tab.id
                  ? 'bg-profiler-dark text-white border-b-2 border-profiler-accent'
                  : 'text-gray-400 hover:text-white hover:bg-profiler-dark/50'
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>
      </header>

      <main className="p-6">
        {showLostWarning && totalLost >= LOST_WARNING_THRESHOLD && (
          <div className={`mb-4 p-4 rounded-lg border flex items-center justify-between ${
            totalLost >= LOST_CRITICAL_THRESHOLD
              ? 'bg-red-500/10 border-red-500/30'
              : 'bg-yellow-500/10 border-yellow-500/30'
          }`}>
            <div className="flex items-center gap-4">
              <div className={`w-3 h-3 rounded-full animate-pulse ${
                totalLost >= LOST_CRITICAL_THRESHOLD ? 'bg-red-500' : 'bg-yellow-500'
              }`}></div>
              <div>
                <h3 className={`font-semibold ${
                  totalLost >= LOST_CRITICAL_THRESHOLD ? 'text-red-300' : 'text-yellow-300'
                }`}>
                  {totalLost >= LOST_CRITICAL_THRESHOLD ? '⚠️ 高负载警告：严重数据丢失' : '⚠️ 性能警告：数据丢失'}
                </h3>
                <p className="text-sm text-gray-400 mt-1">
                  系统处于高负载状态，部分性能数据已丢失。累计丢失 <span className={
                    totalLost >= LOST_CRITICAL_THRESHOLD ? 'text-red-400 font-medium' : 'text-yellow-400 font-medium'
                  }>{totalLost.toLocaleString()}</span> 个样本。
                </p>
                {lostSamples && (
                  <div className="mt-2 flex flex-wrap gap-4 text-xs text-gray-500">
                    <span>内核栈丢失: {lostSamples.kernel_stack || 0}</span>
                    <span>内核CPU丢失: {lostSamples.kernel_cpu || 0}</span>
                    <span>内核系统调用丢失: {lostSamples.kernel_syscall || 0}</span>
                    <span>内核内存丢失: {lostSamples.kernel_mem || 0}</span>
                    <span>用户栈丢失: {lostSamples.user_stack || 0}</span>
                    <span>用户CPU丢失: {lostSamples.user_cpu || 0}</span>
                  </div>
                )}
              </div>
            </div>
            <div className="flex items-center gap-3">
              <button
                onClick={() => setShowLostWarning(false)}
                className="text-gray-400 hover:text-white transition text-sm"
              >
                关闭
              </button>
            </div>
          </div>
        )}

        {showAnomalyNotification && criticalAnomalies.length > 0 && (
          <div className="mb-4 p-4 rounded-lg border bg-red-600/10 border-red-600/30 animate-pulse">
            <div className="flex items-start justify-between">
              <div className="flex items-start gap-4">
                <div className="w-6 h-6 rounded-full bg-red-600 flex items-center justify-center flex-shrink-0 mt-0.5">
                  <span className="text-white text-sm">!</span>
                </div>
                <div>
                  <h3 className="font-semibold text-red-300">
                    🚨 检测到异常调用栈模式
                  </h3>
                  <p className="text-sm text-gray-400 mt-1">
                    孤立森林算法检测到 {criticalAnomalies.length} 个可能异常的调用栈，
                    {lastAnomalyTime && ` 最后检测时间: ${lastAnomalyTime.toLocaleTimeString()}`}
                  </p>
                  <div className="mt-2 space-y-1">
                    {criticalAnomalies.slice(0, 3).map((anomaly, i) => (
                      <div key={i} className="text-xs text-gray-400 bg-profiler-dark/50 px-2 py-1 rounded">
                        <span className={`font-medium ${
                          anomaly.severity === 'critical' ? 'text-red-400' : 'text-orange-400'
                        }`}>
                          [{anomaly.severity.toUpperCase()}]
                        </span>{' '}
                        {anomaly.comm} - {anomaly.description}
                        <span className="text-gray-500 ml-2">
                          (score: {anomaly.score.toFixed(3)})
                        </span>
                      </div>
                    ))}
                  </div>
                  {anomalyResult && (
                    <div className="mt-2 text-xs text-gray-500">
                      模型状态: {anomalyResult.model_trained ? '已训练' : '训练中'} | 
                      阈值: {anomalyResult.threshold?.toFixed(4) || 'N/A'} | 
                      总调用栈: {anomalyResult.total_stacks}
                    </div>
                  )}
                </div>
              </div>
              <div className="flex items-center gap-3">
                <button
                  onClick={() => setShowAnomalyNotification(false)}
                  className="text-gray-400 hover:text-white transition text-sm"
                >
                  关闭
                </button>
              </div>
            </div>
          </div>
        )}

        <TimeRangeSelector
          onRangeChange={handleRangeChange}
          onReplay={handleReplay}
          isReplaying={isReplaying}
        />

        {isReplaying && (
          <div className="mt-4 p-3 bg-purple-500/10 border border-purple-500/30 rounded-lg flex items-center justify-between">
            <div className="flex items-center gap-3">
              <span className="w-2 h-2 bg-purple-500 rounded-full animate-pulse"></span>
              <span className="text-purple-300">
                Replaying data from {timeRange.start.toLocaleString()} to {timeRange.end.toLocaleString()}
              </span>
            </div>
            <div className="text-sm text-gray-400">
              {new Date().toLocaleTimeString()}
            </div>
          </div>
        )}

        <div className="mt-4 space-y-6">
          {(activeTab === 'overview' || activeTab === 'flamegraph') && (
            <FlameGraph
              samples={stackSamples}
              wasmLoaded={wasmLoaded}
              anomalyStacks={anomalyStacks}
            />
          )}

          {(activeTab === 'overview' || activeTab === 'heatmap') && (
            <Heatmap
              data={heatmapData}
              title="CPU Core Load Heatmap"
            />
          )}

          {(activeTab === 'overview' || activeTab === 'processes') && (
            <>
              <SystemMetrics
                data={aggregatedData}
                history={history}
              />

              <ProcessList
                processes={aggregatedData?.processes}
                topProcesses={aggregatedData?.top_processes}
                onProcessSelect={handleProcessSelect}
                selectedProcess={selectedProcess}
              />
            </>
          )}
        </div>

        {selectedProcess && (
          <div className="mt-6 fixed bottom-0 left-0 right-0 bg-profiler-card border-t border-profiler-border p-4 z-50">
            <div className="flex items-center justify-between">
              <div>
                <h3 className="text-lg font-semibold text-white">
                  {selectedProcess.comm} (PID: {selectedProcess.tgid})
                </h3>
                <div className="flex gap-4 mt-1 text-sm text-gray-400">
                  <span>CPU: {selectedProcess.cpu_usage.toFixed(2)}%</span>
                  <span>RSS: {formatBytes(selectedProcess.rss_bytes)}</span>
                  <span>VSZ: {formatBytes(selectedProcess.vsz_bytes)}</span>
                </div>
              </div>
              <button
                onClick={() => setSelectedProcess(null)}
                className="px-4 py-2 bg-profiler-dark text-gray-300 rounded hover:bg-profiler-border transition"
              >
                Close
              </button>
            </div>
          </div>
        )}
      </main>

      <footer className="mt-12 py-4 border-t border-profiler-border text-center text-sm text-gray-500">
        <p>eBPF System Profiler - Built with Go, eBPF, Rust/WASM, and React</p>
      </footer>
    </div>
  );
}

function formatBytes(bytes) {
  if (!bytes) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(2)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}
