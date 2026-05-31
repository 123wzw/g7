let wasmModule = null;
let wasmLoaded = false;

export async function loadWasm() {
  if (wasmLoaded && wasmModule) {
    return wasmModule;
  }

  try {
    wasmModule = await import('flamegraph-wasm');
    await wasmModule.default();
    wasmModule.init();
    wasmLoaded = true;
    console.log('WASM module loaded successfully');
    return wasmModule;
  } catch (error) {
    console.error('Failed to load WASM module:', error);
    throw error;
  }
}

export function getWasmModule() {
  return wasmModule;
}

export function isWasmLoaded() {
  return wasmLoaded;
}

export function parseStackSamples(samples) {
  if (!wasmModule) {
    throw new Error('WASM module not loaded');
  }
  return wasmModule.parse_stack_samples(JSON.stringify(samples));
}

export function buildFlameGraphFromEvents(events) {
  if (!wasmModule) {
    throw new Error('WASM module not loaded');
  }
  return wasmModule.build_flame_graph_from_events(JSON.stringify(events));
}

export function parseHeatmapData(data) {
  if (!wasmModule) {
    throw new Error('WASM module not loaded');
  }
  return wasmModule.parse_heatmap_data(JSON.stringify(data));
}

export function collapseStack(node, targetName) {
  if (!wasmModule) {
    throw new Error('WASM module not loaded');
  }
  return wasmModule.collapse_stack(node, targetName);
}

export function expandStack(node, targetName) {
  if (!wasmModule) {
    throw new Error('WASM module not loaded');
  }
  return wasmModule.expand_stack(node, targetName);
}

export function searchStack(node, query) {
  if (!wasmModule) {
    throw new Error('WASM module not loaded');
  }
  return wasmModule.search_stack(node, query);
}

export function getStackPath(node, targetName) {
  if (!wasmModule) {
    throw new Error('WASM module not loaded');
  }
  return wasmModule.get_stack_path(node, targetName);
}

export function generateDummyFlameGraph() {
  if (!wasmModule) {
    throw new Error('WASM module not loaded');
  }
  return wasmModule.generate_dummy_flame_graph();
}
