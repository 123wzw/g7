use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use wasm_bindgen::prelude::*;

#[derive(Serialize, Deserialize, Debug, Clone)]
pub struct StackFrame {
    pub address: u64,
    pub symbol: String,
}

#[derive(Serialize, Deserialize, Debug)]
pub struct StackSample {
    pub comm: String,
    pub kernel_stack: Vec<u64>,
    pub user_stack: Vec<u64>,
    pub duration_ns: u64,
}

#[derive(Serialize, Deserialize, Debug, Clone)]
pub struct FlameGraphNode {
    pub name: String,
    pub value: u64,
    pub children: Vec<FlameGraphNode>,
}

#[derive(Serialize, Deserialize, Debug)]
pub struct ParseResult {
    pub root: FlameGraphNode,
    pub total_samples: u64,
    pub total_duration: u64,
}

#[derive(Serialize, Deserialize, Debug)]
pub struct HeatmapPoint {
    pub cpu: u32,
    pub time: f64,
    pub load: f64,
}

#[derive(Serialize, Deserialize, Debug)]
pub struct HeatmapResult {
    pub data: Vec<HeatmapPoint>,
    pub cpu_count: u32,
    pub time_range: (f64, f64),
    pub load_range: (f64, f64),
}

#[wasm_bindgen]
extern "C" {
    #[wasm_bindgen(js_namespace = console)]
    fn log(s: &str);
}

#[wasm_bindgen]
pub fn parse_stack_samples(samples_json: &str) -> Result<JsValue, JsValue> {
    let samples: HashMap<String, u64> = serde_json::from_str(samples_json)
        .map_err(|e| JsValue::from_str(&format!("Failed to parse samples: {}", e)))?;

    let mut root = FlameGraphNode {
        name: "root".to_string(),
        value: 0,
        children: Vec::new(),
    };

    let mut total_duration = 0u64;
    let mut total_samples = 0u64;

    for (key, duration) in &samples {
        total_duration += duration;
        total_samples += 1;
        root.value += duration;

        let parts: Vec<&str> = key.split('|').collect();
        if parts.len() < 3 {
            continue;
        }

        let comm = parts[0].to_string();
        let kernel_addrs = parse_addresses(parts[1]);
        let user_addrs = parse_addresses(parts[2]);

        let mut full_stack = Vec::new();
        full_stack.push(format!("[{}]", comm));
        
        for addr in &kernel_addrs {
            full_stack.push(format!("0x{:x}", addr));
        }
        for addr in &user_addrs {
            full_stack.push(format!("0x{:x}", addr));
        }

        insert_stack(&mut root, &full_stack, *duration);
    }

    sort_flame_graph(&mut root);

    let result = ParseResult {
        root,
        total_samples,
        total_duration,
    };

    serde_wasm_bindgen::to_value(&result)
        .map_err(|e| JsValue::from_str(&format!("Serialization error: {}", e)))
}

#[wasm_bindgen]
pub fn build_flame_graph_from_events(events_json: &str) -> Result<JsValue, JsValue> {
    let events: Vec<StackSample> = serde_json::from_str(events_json)
        .map_err(|e| JsValue::from_str(&format!("Failed to parse events: {}", e)))?;

    let mut root = FlameGraphNode {
        name: "root".to_string(),
        value: 0,
        children: Vec::new(),
    };

    let mut total_duration = 0u64;

    for event in &events {
        let duration = event.duration_ns;
        total_duration += duration;
        root.value += duration;

        let mut full_stack = Vec::new();
        full_stack.push(format!("[{}]", event.comm));
        
        for addr in &event.kernel_stack {
            if *addr != 0 {
                full_stack.push(format!("0x{:x}", addr));
            }
        }
        for addr in &event.user_stack {
            if *addr != 0 {
                full_stack.push(format!("0x{:x}", addr));
            }
        }

        insert_stack(&mut root, &full_stack, duration);
    }

    sort_flame_graph(&mut root);

    let result = ParseResult {
        root,
        total_samples: events.len() as u64,
        total_duration,
    };

    serde_wasm_bindgen::to_value(&result)
        .map_err(|e| JsValue::from_str(&format!("Serialization error: {}", e)))
}

fn insert_stack(node: &mut FlameGraphNode, stack: &[String], value: u64) {
    if stack.is_empty() {
        return;
    }

    let frame_name = &stack[0];
    
    if let Some(child) = node.children.iter_mut().find(|c| c.name == *frame_name) {
        child.value += value;
        insert_stack(child, &stack[1..], value);
    } else {
        let mut new_node = FlameGraphNode {
            name: frame_name.clone(),
            value,
            children: Vec::new(),
        };
        insert_stack(&mut new_node, &stack[1..], value);
        node.children.push(new_node);
    }
}

#[wasm_bindgen]
pub fn parse_heatmap_data(data_json: &str) -> Result<JsValue, JsValue> {
    let data: Vec<HeatmapPoint> = serde_json::from_str(data_json)
        .map_err(|e| JsValue::from_str(&format!("Failed to parse heatmap data: {}", e)))?;

    let mut cpu_count = 0u32;
    let mut min_time = f64::INFINITY;
    let mut max_time = f64::NEG_INFINITY;
    let mut min_load = f64::INFINITY;
    let mut max_load = f64::NEG_INFINITY;

    for point in &data {
        if point.cpu + 1 > cpu_count {
            cpu_count = point.cpu + 1;
        }
        if point.time < min_time {
            min_time = point.time;
        }
        if point.time > max_time {
            max_time = point.time;
        }
        if point.load < min_load {
            min_load = point.load;
        }
        if point.load > max_load {
            max_load = point.load;
        }
    }

    let result = HeatmapResult {
        data,
        cpu_count,
        time_range: (min_time, max_time),
        load_range: (min_load, max_load),
    };

    serde_wasm_bindgen::to_value(&result)
        .map_err(|e| JsValue::from_str(&format!("Serialization error: {}", e)))
}

#[wasm_bindgen]
pub fn collapse_stack(node: &JsValue, target_name: &str) -> Result<JsValue, JsValue> {
    let mut node: FlameGraphNode = serde_wasm_bindgen::from_value(node.clone())
        .map_err(|e| JsValue::from_str(&format!("Failed to parse node: {}", e)))?;

    collapse_node(&mut node, target_name);

    serde_wasm_bindgen::to_value(&node)
        .map_err(|e| JsValue::from_str(&format!("Serialization error: {}", e)))
}

#[wasm_bindgen]
pub fn search_stack(node: &JsValue, query: &str) -> Result<JsValue, JsValue> {
    let node: FlameGraphNode = serde_wasm_bindgen::from_value(node.clone())
        .map_err(|e| JsValue::from_str(&format!("Failed to parse node: {}", e)))?;

    let mut results = Vec::new();
    search_node(&node, query, &mut results);

    serde_wasm_bindgen::to_value(&results)
        .map_err(|e| JsValue::from_str(&format!("Serialization error: {}", e)))
}

#[wasm_bindgen]
pub fn get_stack_path(node: &JsValue, target_name: &str) -> Result<JsValue, JsValue> {
    let node: FlameGraphNode = serde_wasm_bindgen::from_value(node.clone())
        .map_err(|e| JsValue::from_str(&format!("Failed to parse node: {}", e)))?;

    let mut path = Vec::new();
    find_path(&node, target_name, &mut path);

    serde_wasm_bindgen::to_value(&path)
        .map_err(|e| JsValue::from_str(&format!("Serialization error: {}", e)))
}

fn parse_addresses(s: &str) -> Vec<u64> {
    s.split(',')
        .filter(|a| !a.is_empty())
        .filter_map(|a| u64::from_str_radix(a.trim_start_matches("0x"), 16).ok())
        .filter(|&a| a != 0)
        .collect()
}

fn sort_flame_graph(node: &mut FlameGraphNode) {
    node.children.sort_by(|a, b| b.value.cmp(&a.value));
    for child in &mut node.children {
        sort_flame_graph(child);
    }
}

fn collapse_node(node: &mut FlameGraphNode, target_name: &str) {
    if node.name == target_name {
        node.children.clear();
        return;
    }
    for child in &mut node.children {
        collapse_node(child, target_name);
    }
}

fn search_node(node: &FlameGraphNode, query: &str, results: &mut Vec<FlameGraphNode>) {
    if node.name.to_lowercase().contains(&query.to_lowercase()) {
        results.push(node.clone());
    }
    for child in &node.children {
        search_node(child, query, results);
    }
}

fn find_path(node: &FlameGraphNode, target_name: &str, path: &mut Vec<String>) -> bool {
    path.push(node.name.clone());
    
    if node.name == target_name {
        return true;
    }
    
    for child in &node.children {
        if find_path(child, target_name, path) {
            return true;
        }
    }
    
    path.pop();
    false
}

#[wasm_bindgen]
pub fn generate_dummy_flame_graph() -> Result<JsValue, JsValue> {
    let samples = vec![
        StackSample {
            comm: "nginx".to_string(),
            kernel_stack: vec![0xffffffff810b0000, 0xffffffff810c0000, 0xffffffff810d0000],
            user_stack: vec![0x00007f0000001000, 0x00007f0000002000],
            duration_ns: 1000000,
        },
        StackSample {
            comm: "node".to_string(),
            kernel_stack: vec![0xffffffff810b0000, 0xffffffff810e0000],
            user_stack: vec![0x00007f0000003000],
            duration_ns: 500000,
        },
        StackSample {
            comm: "postgres".to_string(),
            kernel_stack: vec![0xffffffff810b0000, 0xffffffff810c0000, 0xffffffff810f0000],
            user_stack: vec![0x00007f0000004000, 0x00007f0000005000, 0x00007f0000006000],
            duration_ns: 1500000,
        },
    ];

    let events_json = serde_json::to_string(&samples).unwrap();
    build_flame_graph_from_events(&events_json)
}

#[wasm_bindgen]
pub fn init() {
    console_error_panic_hook::set_once();
}

mod console_error_panic_hook {
    use wasm_bindgen::prelude::*;

    pub fn set_once() {
        std::panic::set_hook(Box::new(|info| {
            let msg = format!("Panic: {}", info);
            web_sys::console::log_1(&JsValue::from_str(&msg));
        }));
    }
}
