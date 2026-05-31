#ifndef __PROFILER_H
#define __PROFILER_H

#define MAX_STACK_DEPTH 64
#define TASK_COMM_LEN 16
#define MAX_SYSCALLS 512
#define PERF_BUFFER_PAGES 64

typedef unsigned long long u64;
typedef unsigned int u32;
typedef unsigned short u16;
typedef unsigned char u8;

enum event_type {
    EVENT_SCHED_SWITCH = 1,
    EVENT_SYSCALL_ENTER,
    EVENT_SYSCALL_EXIT,
    EVENT_MEM_ALLOC,
    EVENT_MEM_FREE,
    EVENT_CPU_SAMPLE,
};

struct stack_event {
    u64 timestamp;
    u32 pid;
    u32 tgid;
    u32 cpu;
    u32 event_type;
    u64 duration_ns;
    u64 count;
    char comm[TASK_COMM_LEN];
    u32 kernel_stack_len;
    u32 user_stack_len;
    u64 kernel_stack[MAX_STACK_DEPTH];
    u64 user_stack[MAX_STACK_DEPTH];
};

struct cpu_sample {
    u64 timestamp;
    u32 pid;
    u32 tgid;
    u32 cpu;
    u64 user_time_ns;
    u64 system_time_ns;
    u64 total_time_ns;
    u64 vsz;
    u64 rss;
    char comm[TASK_COMM_LEN];
};

struct syscall_event {
    u64 timestamp;
    u32 pid;
    u32 tgid;
    u32 cpu;
    u32 syscall_nr;
    u64 duration_ns;
    u64 args[6];
    u64 ret;
    char comm[TASK_COMM_LEN];
};

struct mem_event {
    u64 timestamp;
    u32 pid;
    u32 tgid;
    u32 cpu;
    u64 addr;
    u64 size;
    u32 event_type;
    char comm[TASK_COMM_LEN];
};

struct cpu_stats {
    u64 idle_time;
    u64 busy_time;
    u64 total_time;
    u32 context_switches;
};

struct process_key {
    u32 tgid;
    u32 pid;
};

struct process_info {
    char comm[TASK_COMM_LEN];
    u64 total_cpu_time;
    u64 user_cpu_time;
    u64 sys_cpu_time;
    u64 total_memory;
    u64 rss_memory;
    u64 last_sched_in;
    u32 cpu_usage;
};

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __uint(max_entries, 65536);
    __type(key, u32);
    __type(value, struct process_info);
} process_map SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_STACK_TRACE);
    __uint(key_size, sizeof(u32));
    __uint(value_size, MAX_STACK_DEPTH * sizeof(u64));
    __uint(max_entries, 65536);
} stack_traces SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERF_EVENT_ARRAY);
    __uint(key_size, sizeof(u32));
    __uint(value_size, sizeof(u32));
} stack_events SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERF_EVENT_ARRAY);
    __uint(key_size, sizeof(u32));
    __uint(value_size, sizeof(u32));
} cpu_events SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERF_EVENT_ARRAY);
    __uint(key_size, sizeof(u32));
    __uint(value_size, sizeof(u32));
} syscall_events SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERF_EVENT_ARRAY);
    __uint(key_size, sizeof(u32));
    __uint(value_size, sizeof(u32));
} mem_events SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __uint(max_entries, 65536);
    __type(key, u32);
    __type(value, u64);
} syscall_start SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __uint(max_entries, 65536);
    __type(key, struct process_key);
    __type(value, u64);
} sched_start SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_HASH);
    __uint(max_entries, 4096);
    __type(key, u32);
    __type(value, struct cpu_stats);
} cpu_map SEC(".maps");

#endif
