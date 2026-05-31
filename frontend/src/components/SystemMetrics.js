import React from 'react';
import { AreaChart, Area, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer } from 'recharts';

function formatBytes(bytes) {
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export default function SystemMetrics({ data, history = [] }) {
  const chartData = history.slice(-30);

  const numCPUs = data?.cpu_cores?.length || 8;
  const totalCPU = data?.total_cpu_usage || 0;
  const totalMemory = data?.total_memory || 0;

  const cpuPerCore = (totalCPU / numCPUs).toFixed(1);

  return (
    <div className="bg-profiler-card rounded-lg p-6">
      <h2 className="text-xl font-semibold text-white mb-4">System Overview</h2>
      
      <div className="grid grid-cols-2 md:grid-cols-4 gap-4 mb-6">
        <div className="bg-profiler-dark rounded-lg p-4">
          <div className="text-sm text-gray-400 mb-1">Total CPU Usage</div>
          <div className={`text-3xl font-bold ${
            totalCPU >= 80 * numCPUs ? 'text-red-400' :
            totalCPU >= 50 * numCPUs ? 'text-yellow-400' :
            totalCPU >= 20 * numCPUs ? 'text-orange-400' : 'text-green-400'
          }`}>
            {totalCPU.toFixed(1)}%
          </div>
          <div className="text-xs text-gray-500 mt-1">
            {cpuPerCore}% average across {numCPUs} cores
          </div>
        </div>

        <div className="bg-profiler-dark rounded-lg p-4">
          <div className="text-sm text-gray-400 mb-1">Memory Usage</div>
          <div className="text-3xl font-bold text-blue-400">
            {formatBytes(totalMemory)}
          </div>
          <div className="text-xs text-gray-500 mt-1">
            {history.length > 0 ? `${history.length} data points` : 'Monitoring...'}
          </div>
        </div>

        <div className="bg-profiler-dark rounded-lg p-4">
          <div className="text-sm text-gray-400 mb-1">Active Processes</div>
          <div className="text-3xl font-bold text-purple-400">
            {data?.processes?.length || 0}
          </div>
          <div className="text-xs text-gray-500 mt-1">
            Top 10 displayed in table
          </div>
        </div>

        <div className="bg-profiler-dark rounded-lg p-4">
          <div className="text-sm text-gray-400 mb-1">CPU Cores</div>
          <div className="text-3xl font-bold text-cyan-400">
            {numCPUs}
          </div>
          <div className="text-xs text-gray-500 mt-1">
            {data?.cpu_cores?.filter(c => c.usage_percent > 50).length || 0} cores > 50%
          </div>
        </div>
      </div>

      {chartData.length > 0 && (
        <div className="h-48">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={chartData}>
              <defs>
                <linearGradient id="cpuGradient" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor="#3b82f6" stopOpacity={0.8}/>
                  <stop offset="95%" stopColor="#3b82f6" stopOpacity={0}/>
                </linearGradient>
                <linearGradient id="memGradient" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="5%" stopColor="#8b5cf6" stopOpacity={0.8}/>
                  <stop offset="95%" stopColor="#8b5cf6" stopOpacity={0}/>
                </linearGradient>
              </defs>
              <CartesianGrid strokeDasharray="3 3" stroke="#334155" />
              <XAxis 
                dataKey="time" 
                stroke="#64748b"
                tick={{ fontSize: 10, fill: '#94a3b8' }}
                tickFormatter={(v) => new Date(v).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}
              />
              <YAxis 
                stroke="#64748b"
                tick={{ fontSize: 10, fill: '#94a3b8' }}
              />
              <Tooltip
                contentStyle={{
                  backgroundColor: '#1e293b',
                  border: '1px solid #334155',
                  borderRadius: '6px',
                  fontSize: '12px',
                }}
                labelStyle={{ color: '#e2e8f0' }}
                formatter={(value, name) => [
                  name === 'cpu' ? `${value.toFixed(1)}%` : formatBytes(value),
                  name === 'cpu' ? 'CPU Usage' : 'Memory Usage'
                ]}
                labelFormatter={(label) => new Date(label).toLocaleString()}
              />
              <Area
                type="monotone"
                dataKey="cpu"
                stroke="#3b82f6"
                fillOpacity={1}
                fill="url(#cpuGradient)"
                name="cpu"
              />
              <Area
                type="monotone"
                dataKey="memory"
                stroke="#8b5cf6"
                fillOpacity={1}
                fill="url(#memGradient)"
                name="memory"
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      )}

      {data?.cpu_cores && data.cpu_cores.length > 0 && (
        <div className="mt-4 pt-4 border-t border-profiler-border">
          <div className="text-sm text-gray-400 mb-3">Per-Core Usage</div>
          <div className="grid grid-cols-4 md:grid-cols-8 lg:grid-cols-12 gap-2">
            {data.cpu_cores.map((core) => (
              <div key={core.cpu} className="text-center">
                <div className="text-xs text-gray-500 mb-1">CPU {core.cpu}</div>
                <div className="h-20 bg-profiler-dark rounded relative overflow-hidden">
                  <div
                    className={`absolute bottom-0 left-0 right-0 ${
                      core.usage_percent >= 80 ? 'bg-red-500' :
                      core.usage_percent >= 50 ? 'bg-yellow-500' :
                      core.usage_percent >= 20 ? 'bg-orange-500' : 'bg-green-500'
                    }`}
                    style={{ height: `${Math.min(core.usage_percent, 100)}%` }}
                  />
                  <div className="absolute inset-0 flex items-center justify-center">
                    <span className="text-xs font-bold text-white drop-shadow-lg">
                      {core.usage_percent.toFixed(0)}%
                    </span>
                  </div>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
