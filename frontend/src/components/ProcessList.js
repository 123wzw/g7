import React, { useState, useMemo } from 'react';

function formatBytes(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(2)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function formatCPU(percent) {
  if (percent >= 10) return percent.toFixed(1) + '%';
  return percent.toFixed(2) + '%';
}

function getCPUColor(percent) {
  if (percent >= 80) return 'text-red-400';
  if (percent >= 50) return 'text-yellow-400';
  if (percent >= 20) return 'text-orange-400';
  return 'text-green-400';
}

function getCPUBg(percent) {
  if (percent >= 80) return 'bg-red-500/20';
  if (percent >= 50) return 'bg-yellow-500/20';
  if (percent >= 20) return 'bg-orange-500/20';
  return 'bg-green-500/20';
}

export default function ProcessList({ processes, topProcesses, onProcessSelect, selectedProcess }) {
  const [sortKey, setSortKey] = useState('cpu_usage');
  const [sortDesc, setSortDesc] = useState(true);
  const [filter, setFilter] = useState('');
  const [showOnlyTop, setShowOnlyTop] = useState(false);

  const displayProcesses = useMemo(() => {
    let list = showOnlyTop ? (topProcesses || []) : (processes || []);
    
    if (filter) {
      const lowerFilter = filter.toLowerCase();
      list = list.filter(p => 
        p.comm.toLowerCase().includes(lowerFilter) ||
        String(p.tgid).includes(filter)
      );
    }

    return [...list].sort((a, b) => {
      let aVal = a[sortKey];
      let bVal = b[sortKey];
      
      if (typeof aVal === 'string') {
        aVal = aVal.toLowerCase();
        bVal = bVal.toLowerCase();
      }
      
      if (sortDesc) {
        return aVal > bVal ? -1 : aVal < bVal ? 1 : 0;
      }
      return aVal < bVal ? -1 : aVal > bVal ? 1 : 0;
    });
  }, [processes, topProcesses, sortKey, sortDesc, filter, showOnlyTop]);

  const handleSort = (key) => {
    if (sortKey === key) {
      setSortDesc(!sortDesc);
    } else {
      setSortKey(key);
      setSortDesc(true);
    }
  };

  const SortIcon = ({ columnKey }) => {
    if (sortKey !== columnKey) return <span className="text-gray-600">↕</span>;
    return <span className="text-profiler-accent">{sortDesc ? '↓' : '↑'}</span>;
  };

  if (!processes || processes.length === 0) {
    return (
      <div className="bg-profiler-card rounded-lg p-6">
        <div className="flex items-center justify-between mb-4">
          <h2 className="text-xl font-semibold text-white">Processes</h2>
          <div className="flex gap-2">
            <input
              type="text"
              placeholder="Filter..."
              className="px-3 py-1 bg-profiler-dark border border-profiler-border rounded text-sm text-white"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              disabled
            />
          </div>
        </div>
        <div className="flex items-center justify-center h-64 text-gray-400">
          Waiting for process data...
        </div>
      </div>
    );
  }

  return (
    <div className="bg-profiler-card rounded-lg p-6">
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-4">
          <h2 className="text-xl font-semibold text-white">Processes</h2>
          <span className="text-sm text-gray-400">
            {displayProcesses.length} / {processes.length} processes
          </span>
        </div>
        <div className="flex gap-2">
          <label className="flex items-center gap-2 text-sm text-gray-300">
            <input
              type="checkbox"
              checked={showOnlyTop}
              onChange={(e) => setShowOnlyTop(e.target.checked)}
              className="rounded bg-profiler-dark border-profiler-border"
            />
            Top 10 only
          </label>
          <input
            type="text"
            placeholder="Filter by name/PID..."
            className="px-3 py-1 bg-profiler-dark border border-profiler-border rounded text-sm text-white w-40"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
        </div>
      </div>

      <div className="overflow-x-auto scrollbar-thin">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-gray-400 border-b border-profiler-border">
              <th className="pb-2 pr-4 cursor-pointer hover:text-white" onClick={() => handleSort('tgid')}>
                PID <SortIcon columnKey="tgid" />
              </th>
              <th className="pb-2 pr-4 cursor-pointer hover:text-white" onClick={() => handleSort('comm')}>
                Name <SortIcon columnKey="comm" />
              </th>
              <th className="pb-2 pr-4 cursor-pointer hover:text-white text-right" onClick={() => handleSort('cpu_usage')}>
                CPU % <SortIcon columnKey="cpu_usage" />
              </th>
              <th className="pb-2 pr-4 cursor-pointer hover:text-white text-right" onClick={() => handleSort('rss_bytes')}>
                RSS <SortIcon columnKey="rss_bytes" />
              </th>
              <th className="pb-2 pr-4 cursor-pointer hover:text-white text-right" onClick={() => handleSort('vsz_bytes')}>
                VSZ <SortIcon columnKey="vsz_bytes" />
              </th>
              <th className="pb-2 pr-4 text-right">User CPU</th>
              <th className="pb-2 text-right">Sys CPU</th>
            </tr>
          </thead>
          <tbody>
            {displayProcesses.map((proc) => (
              <tr
                key={proc.tgid}
                className={`process-row border-b border-profiler-border/50 ${
                  selectedProcess?.tgid === proc.tgid ? 'bg-profiler-accent/20' : ''
                }`}
                onClick={() => onProcessSelect?.(proc)}
              >
                <td className="py-2 pr-4 font-mono text-gray-300">{proc.tgid}</td>
                <td className="py-2 pr-4">
                  <span className="font-medium text-white">{proc.comm}</span>
                </td>
                <td className="py-2 pr-4 text-right">
                  <div className="flex items-center justify-end gap-2">
                    <div className="w-24 h-2 bg-profiler-dark rounded-full overflow-hidden">
                      <div
                        className={`h-full ${getCPUBg(proc.cpu_usage)}`}
                        style={{ width: `${Math.min(proc.cpu_usage, 100)}%` }}
                      />
                    </div>
                    <span className={`font-mono w-16 ${getCPUColor(proc.cpu_usage)}`}>
                      {formatCPU(proc.cpu_usage)}
                    </span>
                  </div>
                </td>
                <td className="py-2 pr-4 text-right font-mono text-gray-300">
                  {formatBytes(proc.rss_bytes)}
                </td>
                <td className="py-2 pr-4 text-right font-mono text-gray-400">
                  {formatBytes(proc.vsz_bytes)}
                </td>
                <td className="py-2 pr-4 text-right font-mono text-gray-300">
                  {formatBytes(proc.user_cpu_ns / 1000000)}
                </td>
                <td className="py-2 text-right font-mono text-gray-300">
                  {formatBytes(proc.system_cpu_ns / 1000000)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {displayProcesses.length === 0 && (
        <div className="text-center py-8 text-gray-400">
          No processes match the filter
        </div>
      )}
    </div>
  );
}
