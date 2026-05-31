import React, { useState } from 'react';

const PRESETS = [
  { label: 'Last 15 min', hours: 0.25 },
  { label: 'Last 1 hour', hours: 1 },
  { label: 'Last 6 hours', hours: 6 },
  { label: 'Last 24 hours', hours: 24 },
  { label: 'Last 7 days', hours: 168 },
];

const INTERVALS = [
  { label: '1 sec', value: '1s' },
  { label: '10 sec', value: '10s' },
  { label: '1 min', value: '1m' },
  { label: '5 min', value: '5m' },
  { label: '15 min', value: '15m' },
  { label: '1 hour', value: '1h' },
];

export default function TimeRangeSelector({ onRangeChange, onReplay, isReplaying }) {
  const [selectedPreset, setSelectedPreset] = useState(1);
  const [customStart, setCustomStart] = useState('');
  const [customEnd, setCustomEnd] = useState('');
  const [useCustom, setUseCustom] = useState(false);
  const [interval, setInterval] = useState('1m');
  const [replaySpeed, setReplaySpeed] = useState(1);

  const handlePresetClick = (index) => {
    setSelectedPreset(index);
    setUseCustom(false);
    const hours = PRESETS[index].hours;
    const end = new Date();
    const start = new Date(end.getTime() - hours * 60 * 60 * 1000);
    onRangeChange?.({ start, end, interval });
  };

  const handleApply = () => {
    if (customStart && customEnd) {
      const start = new Date(customStart);
      const end = new Date(customEnd);
      if (start < end) {
        onRangeChange?.({ start, end, interval });
      }
    }
  };

  const handleReplay = () => {
    const end = new Date();
    const start = new Date(end.getTime() - PRESETS[selectedPreset].hours * 60 * 60 * 1000);
    onReplay?.({
      action: isReplaying ? 'stop' : 'start',
      speed: replaySpeed,
      start,
      end,
    });
  };

  const now = new Date();
  const oneHourAgo = new Date(now.getTime() - 60 * 60 * 1000);

  return (
    <div className="bg-profiler-card rounded-lg p-4">
      <div className="flex flex-wrap items-center gap-4">
        <div className="flex items-center gap-2">
          <span className="text-sm text-gray-400">Time Range:</span>
          <div className="flex gap-1">
            {PRESETS.map((preset, i) => (
              <button
                key={i}
                onClick={() => handlePresetClick(i)}
                className={`px-3 py-1 text-sm rounded transition ${
                  selectedPreset === i && !useCustom
                    ? 'bg-profiler-accent text-white'
                    : 'bg-profiler-dark text-gray-300 hover:bg-profiler-border'
                }`}
              >
                {preset.label}
              </button>
            ))}
            <button
              onClick={() => setUseCustom(!useCustom)}
              className={`px-3 py-1 text-sm rounded transition ${
                useCustom
                  ? 'bg-profiler-accent text-white'
                  : 'bg-profiler-dark text-gray-300 hover:bg-profiler-border'
              }`}
            >
              Custom
            </button>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <span className="text-sm text-gray-400">Interval:</span>
          <select
            value={interval}
            onChange={(e) => setInterval(e.target.value)}
            className="px-2 py-1 bg-profiler-dark border border-profiler-border rounded text-sm text-white"
          >
            {INTERVALS.map((int) => (
              <option key={int.value} value={int.value}>
                {int.label}
              </option>
            ))}
          </select>
        </div>

        {useCustom && (
          <div className="flex items-center gap-2 animate-slideIn">
            <input
              type="datetime-local"
              value={customStart || oneHourAgo.toISOString().slice(0, 16)}
              onChange={(e) => setCustomStart(e.target.value)}
              className="px-2 py-1 bg-profiler-dark border border-profiler-border rounded text-sm text-white"
            />
            <span className="text-gray-500">to</span>
            <input
              type="datetime-local"
              value={customEnd || now.toISOString().slice(0, 16)}
              onChange={(e) => setCustomEnd(e.target.value)}
              className="px-2 py-1 bg-profiler-dark border border-profiler-border rounded text-sm text-white"
            />
            <button
              onClick={handleApply}
              className="px-3 py-1 bg-green-600 text-white rounded text-sm hover:bg-green-700 transition"
            >
              Apply
            </button>
          </div>
        )}

        <div className="flex items-center gap-2 ml-auto">
          <span className="text-sm text-gray-400">Replay:</span>
          <select
            value={replaySpeed}
            onChange={(e) => setReplaySpeed(Number(e.target.value))}
            className="px-2 py-1 bg-profiler-dark border border-profiler-border rounded text-sm text-white"
          >
            <option value={0.25}>0.25x</option>
            <option value={0.5}>0.5x</option>
            <option value={1}>1x</option>
            <option value={2}>2x</option>
            <option value={4}>4x</option>
            <option value={8}>8x</option>
          </select>
          <button
            onClick={handleReplay}
            className={`px-4 py-1 rounded text-sm transition ${
              isReplaying
                ? 'bg-red-600 text-white hover:bg-red-700'
                : 'bg-purple-600 text-white hover:bg-purple-700'
            }`}
          >
            {isReplaying ? 'Stop Replay' : 'Start Replay'}
          </button>
        </div>
      </div>
    </div>
  );
}
