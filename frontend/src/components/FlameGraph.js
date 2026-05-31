import React, { useState, useEffect, useRef, useCallback } from 'react';
import { parseStackSamples, collapseStack, searchStack } from '../utils/wasm';

function generateColor(name, isKernel, isAnomaly, severity) {
  if (isAnomaly) {
    switch (severity) {
      case 'critical':
        return '#dc2626';
      case 'high':
        return '#ef4444';
      case 'medium':
        return '#f87171';
      case 'low':
        return '#fca5a5';
      default:
        return '#ef4444';
    }
  }

  let hash = 0;
  for (let i = 0; i < name.length; i++) {
    hash = ((hash << 5) - hash) + name.charCodeAt(i);
    hash = hash & hash;
  }
  
  const hue = Math.abs(hash) % 360;
  
  if (name.startsWith('[') || isKernel) {
    return `hsl(${hue}, 70%, 45%)`;
  }
  
  return `hsl(${hue}, 60%, 55%)`;
}

function formatDuration(ns) {
  if (ns < 1000) return `${ns}ns`;
  if (ns < 1000000) return `${(ns / 1000).toFixed(2)}μs`;
  if (ns < 1000000000) return `${(ns / 1000000).toFixed(2)}ms`;
  return `${(ns / 1000000000).toFixed(2)}s`;
}

export default function FlameGraph({ samples, wasmLoaded, anomalyStacks = {} }) {
  const containerRef = useRef(null);
  const [flameData, setFlameData] = useState(null);
  const [tooltip, setTooltip] = useState(null);
  const [zoomPath, setZoomPath] = useState(['root']);
  const [searchQuery, setSearchQuery] = useState('');
  const [searchResults, setSearchResults] = useState([]);
  const [collapsedNodes, setCollapsedNodes] = useState(new Set());
  const [dimensions, setDimensions] = useState({ width: 1200, height: 300 });
  const frameHeight = 18;

  const checkAnomaly = useCallback((nodeName) => {
    return anomalyStacks[nodeName] || null;
  }, [anomalyStacks]);

  useEffect(() => {
    if (wasmLoaded && samples && Object.keys(samples).length > 0) {
      try {
        const result = parseStackSamples(samples);
        setFlameData(result);
      } catch (error) {
        console.error('Failed to parse stack samples:', error);
      }
    }
  }, [samples, wasmLoaded]);

  useEffect(() => {
    if (wasmLoaded && flameData && searchQuery) {
      try {
        const results = searchStack(flameData.root, searchQuery);
        setSearchResults(results);
      } catch (error) {
        console.error('Search error:', error);
      }
    } else {
      setSearchResults([]);
    }
  }, [flameData, searchQuery, wasmLoaded]);

  useEffect(() => {
    function updateDimensions() {
      if (containerRef.current) {
        setDimensions({
          width: containerRef.current.clientWidth - 32,
          height: 300,
        });
      }
    }

    updateDimensions();
    window.addEventListener('resize', updateDimensions);
    return () => window.removeEventListener('resize', updateDimensions);
  }, []);

  const handleFrameClick = useCallback((node, path) => {
    if (collapsedNodes.has(node.name)) {
      const newCollapsed = new Set(collapsedNodes);
      newCollapsed.delete(node.name);
      setCollapsedNodes(newCollapsed);
    } else if (node.children && node.children.length > 0) {
      setZoomPath([...path, node.name]);
    }
  }, [collapsedNodes]);

  const handleFrameRightClick = useCallback((e, node) => {
    e.preventDefault();
    e.stopPropagation();
    if (node.children && node.children.length > 0) {
      try {
        if (wasmLoaded) {
          const collapsed = collapseStack(flameData.root, node.name);
          setFlameData({ ...flameData, root: collapsed });
        }
        const newCollapsed = new Set(collapsedNodes);
        newCollapsed.add(node.name);
        setCollapsedNodes(newCollapsed);
      } catch (error) {
        console.error('Collapse error:', error);
      }
    }
  }, [flameData, collapsedNodes, wasmLoaded]);

  const handleMouseMove = useCallback((e, node) => {
    if (!flameData) return;
    const percentage = flameData.root.value > 0 
      ? ((node.value / flameData.root.value) * 100).toFixed(2) 
      : 0;
    const anomaly = checkAnomaly(node.name);
    setTooltip({
      x: e.clientX + 10,
      y: e.clientY + 10,
      name: node.name,
      value: node.value,
      percentage,
      children: node.children?.length || 0,
      anomaly,
    });
  }, [flameData, checkAnomaly]);

  const handleMouseLeave = useCallback(() => {
    setTooltip(null);
  }, []);

  const handleReset = useCallback(() => {
    setZoomPath(['root']);
    setCollapsedNodes(new Set());
  }, []);

  const findNodeByPath = (node, path, index = 0) => {
    if (index >= path.length || path[index] !== node.name) {
      return null;
    }
    if (index === path.length - 1) {
      return node;
    }
    for (const child of node.children || []) {
      const found = findNodeByPath(child, path, index + 1);
      if (found) return found;
    }
    return null;
  };

  const renderFrames = () => {
    if (!flameData) return null;

    const rootNode = findNodeByPath(flameData.root, zoomPath) || flameData.root;
    const totalValue = rootNode.value;
    const frames = [];

    const traverse = (node, depth, startX, total) => {
      if (total === 0) return;
      
      const width = (node.value / total) * dimensions.width;
      const x = startX;
      const y = dimensions.height - (depth + 1) * frameHeight;
      
      const isHighlighted = searchResults.some(r => r.name === node.name);
      const isCollapsed = collapsedNodes.has(node.name);
      const isKernel = node.name.startsWith('0xffffffff');
      const anomaly = checkAnomaly(node.name);
      const isAnomaly = !!anomaly;

      frames.push(
        <div
          key={`${node.name}-${depth}-${startX}`}
          className={`flamegraph-frame ${isCollapsed ? 'collapsed' : ''} ${isAnomaly ? 'anomaly-node' : ''}`}
          style={{
            left: x,
            top: y,
            width: Math.max(width, 2),
            height: frameHeight - 2,
            backgroundColor: generateColor(node.name, isKernel, isAnomaly, anomaly?.severity),
            opacity: searchQuery ? (isHighlighted ? 1 : 0.3) : 1,
            boxShadow: isAnomaly ? '0 0 8px rgba(239, 68, 68, 0.8)' : 'none',
            zIndex: isAnomaly ? 10 : 1,
          }}
          onClick={() => handleFrameClick(node, zoomPath)}
          onContextMenu={(e) => handleFrameRightClick(e, node)}
          onMouseMove={(e) => handleMouseMove(e, node)}
          onMouseLeave={handleMouseLeave}
          title={node.name}
        >
          {width > 50 && (
            <span className="text-white truncate px-1">
              {isAnomaly && '⚠️ '}
              {node.name} ({formatDuration(node.value)})
            </span>
          )}
        </div>
      );

      if (!isCollapsed && node.children) {
        let childX = startX;
        for (const child of node.children) {
          traverse(child, depth + 1, childX, total);
          childX += (child.value / total) * dimensions.width;
        }
      }
    };

    traverse(rootNode, 0, 0, totalValue);
    return frames;
  };

  if (!flameData) {
    return (
      <div className="bg-profiler-card rounded-lg p-6">
        <div className="flex items-center justify-between mb-4">
          <h2 className="text-xl font-semibold text-white">Flame Graph</h2>
          <div className="flex gap-2">
            <input
              type="text"
              placeholder="Search..."
              className="px-3 py-1 bg-profiler-dark border border-profiler-border rounded text-sm text-white"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              disabled
            />
          </div>
        </div>
        <div className="flex items-center justify-center h-64 text-gray-400">
          {wasmLoaded ? 'Waiting for stack samples...' : 'Loading WASM module...'}
        </div>
      </div>
    );
  }

  return (
    <div className="bg-profiler-card rounded-lg p-6">
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-4">
          <h2 className="text-xl font-semibold text-white">Flame Graph</h2>
          <div className="text-sm text-gray-400">
            {flameData.total_samples} samples, {formatDuration(flameData.total_duration)} total
          </div>
        </div>
        <div className="flex gap-2">
          <input
            type="text"
            placeholder="Search..."
            className="px-3 py-1 bg-profiler-dark border border-profiler-border rounded text-sm text-white"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
          />
          {zoomPath.length > 1 && (
            <button
              onClick={handleReset}
              className="px-3 py-1 bg-profiler-accent text-white rounded text-sm hover:bg-blue-600 transition"
            >
              Reset View
            </button>
          )}
        </div>
      </div>

      <div className="flex items-center gap-2 mb-3 text-sm">
        <span className="text-gray-400">Path:</span>
        {zoomPath.map((name, i) => (
          <React.Fragment key={i}>
            {i > 0 && <span className="text-gray-600">›</span>}
            <button
              onClick={() => setZoomPath(zoomPath.slice(0, i + 1))}
              className={`px-2 py-0.5 rounded ${i === zoomPath.length - 1 ? 'bg-profiler-accent text-white' : 'text-gray-300 hover:bg-profiler-border'}`}
            >
              {name}
            </button>
          </React.Fragment>
        ))}
      </div>

      <div
        ref={containerRef}
        className="flamegraph-container scrollbar-thin"
        style={{ height: dimensions.height + 20 }}
      >
        <div className="relative" style={{ width: dimensions.width, height: dimensions.height }}>
          {renderFrames()}
        </div>
      </div>

      <div className="flex items-center gap-4 mt-3 text-xs text-gray-400">
        <span>Click: Zoom in</span>
        <span>Right-click: Collapse</span>
        <span className="flex items-center gap-2">
          <span className="inline-block w-3 h-3" style={{ backgroundColor: generateColor('[test]', true) }}></span>
          Kernel / Process
        </span>
        <span className="flex items-center gap-2">
          <span className="inline-block w-3 h-3" style={{ backgroundColor: generateColor('test', false) }}></span>
          User space
        </span>
      </div>

      {searchResults.length > 0 && (
        <div className="mt-3 p-3 bg-profiler-dark rounded">
          <div className="text-sm text-gray-400 mb-2">
            Found {searchResults.length} matches for "{searchQuery}"
          </div>
          <div className="max-h-32 overflow-y-auto scrollbar-thin">
            {searchResults.map((result, i) => (
              <div
                key={i}
                className="text-sm text-gray-300 py-1 px-2 hover:bg-profiler-border rounded cursor-pointer"
                onClick={() => {
                  setSearchQuery('');
                }}
              >
                {result.name} - {formatDuration(result.value)}
              </div>
            ))}
          </div>
        </div>
      )}

      {tooltip && (
        <div
          className="flamegraph-tooltip"
          style={{ left: tooltip.x, top: tooltip.y }}
        >
          <div className="font-semibold text-white mb-1">
            {tooltip.anomaly && '⚠️ '}
            {tooltip.name}
          </div>
          <div className="text-gray-300">Duration: {formatDuration(tooltip.value)}</div>
          <div className="text-gray-300">Percentage: {tooltip.percentage}%</div>
          <div className="text-gray-300">Children: {tooltip.children}</div>
          {tooltip.anomaly && (
            <>
              <div className="border-t border-gray-600 mt-2 pt-2">
                <div className={`font-semibold ${
                  tooltip.anomaly.severity === 'critical' ? 'text-red-400' :
                  tooltip.anomaly.severity === 'high' ? 'text-orange-400' :
                  tooltip.anomaly.severity === 'medium' ? 'text-yellow-400' : 'text-gray-400'
                }`}>
                  {tooltip.anomaly.description}
                </div>
                <div className="text-xs text-gray-400 mt-1">
                  Score: {tooltip.anomaly.score.toFixed(4)} | 
                  Severity: {tooltip.anomaly.severity} |
                  Count: {tooltip.anomaly.count}
                </div>
                {tooltip.anomaly.comm && (
                  <div className="text-xs text-gray-400">
                    Process: {tooltip.anomaly.comm}
                  </div>
                )}
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}
