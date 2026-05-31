#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>
#include <bpf/bpf_core_read.h>
#include "profiler.h"

char LICENSE[] SEC("license") = "GPL";

static __always_inline u64 get_current_time_ns(void) {
    return bpf_ktime_get_ns();
}

static __always_inline void read_stack(struct stack_event *event) {
    event->kernel_stack_len = bpf_get_stackid(
        (void *)__builtin_frame_address(0),
        &stack_traces,
        BPF_F_FAST_STACK_CMP);
    
    if (event->kernel_stack_len > 0 && event->kernel_stack_len < MAX_STACK_DEPTH) {
        bpf_get_stack(
            (void *)__builtin_frame_address(0),
            event->kernel_stack,
            sizeof(event->kernel_stack),
            BPF_F_FAST_STACK_CMP);
    }

    event->user_stack_len = bpf_get_stackid(
        (void *)__builtin_frame_address(0),
        &stack_traces,
        BPF_F_USER_STACK | BPF_F_FAST_STACK_CMP);
    
    if (event->user_stack_len > 0 && event->user_stack_len < MAX_STACK_DEPTH) {
        bpf_get_stack(
            (void *)__builtin_frame_address(0),
            event->user_stack,
            sizeof(event->user_stack),
            BPF_F_USER_STACK | BPF_F_FAST_STACK_CMP);
    }
}

SEC("tp_btf/sched_switch")
int BPF_PROG(sched_switch_trace, bool preempt, struct task_struct *prev, struct task_struct *next) {
    u64 now = get_current_time_ns();
    u32 prev_pid = BPF_CORE_READ(prev, pid);
    u32 prev_tgid = BPF_CORE_READ(prev, tgid);
    u32 next_pid = BPF_CORE_READ(next, pid);
    u32 next_tgid = BPF_CORE_READ(next, tgid);
    u32 cpu = bpf_get_smp_processor_id();

    struct process_key prev_key = {.tgid = prev_tgid, .pid = prev_pid};
    u64 *last_time = bpf_map_lookup_elem(&sched_start, &prev_key);
    
    if (last_time && *last_time > 0) {
        u64 delta = now - *last_time;
        
        struct process_info *pinfo = bpf_map_lookup_elem(&process_map, &prev_tgid);
        if (pinfo) {
            pinfo->total_cpu_time += delta;
            pinfo->sys_cpu_time += delta;
            pinfo->last_sched_in = 0;
        }

        struct stack_event event = {};
        event.timestamp = now;
        event.pid = prev_pid;
        event.tgid = prev_tgid;
        event.cpu = cpu;
        event.event_type = EVENT_SCHED_SWITCH;
        event.duration_ns = delta;
        bpf_probe_read_kernel_str(&event.comm, sizeof(event.comm), BPF_CORE_READ(prev, comm));
        read_stack(&event);
        bpf_perf_event_output(ctx, &stack_events, BPF_F_CURRENT_CPU, &event, sizeof(event));
    }

    struct process_key next_key = {.tgid = next_tgid, .pid = next_pid};
    bpf_map_update_elem(&sched_start, &next_key, &now, BPF_ANY);

    struct process_info *next_info = bpf_map_lookup_elem(&process_map, &next_tgid);
    if (!next_info) {
        struct process_info new_info = {};
        bpf_probe_read_kernel_str(&new_info.comm, sizeof(new_info.comm), BPF_CORE_READ(next, comm));
        new_info.last_sched_in = now;
        bpf_map_update_elem(&process_map, &next_tgid, &new_info, BPF_ANY);
    } else {
        next_info->last_sched_in = now;
    }

    struct cpu_stats *stats = bpf_map_lookup_elem(&cpu_map, &cpu);
    if (stats) {
        stats->context_switches++;
    } else {
        struct cpu_stats new_stats = {};
        new_stats.context_switches = 1;
        bpf_map_update_elem(&cpu_map, &cpu, &new_stats, BPF_ANY);
    }

    return 0;
}

SEC("tracepoint/raw_syscalls/sys_enter")
int BPF_PROG(sys_enter_trace, long id, unsigned long *args) {
    u64 now = get_current_time_ns();
    u32 pid = bpf_get_current_pid_tgid();
    u32 tid = pid & 0xffffffff;
    u32 tgid = pid >> 32;
    u32 cpu = bpf_get_smp_processor_id();

    u64 key = (u64)tid << 32 | (u32)id;
    bpf_map_update_elem(&syscall_start, &key, &now, BPF_ANY);

    return 0;
}

SEC("tracepoint/raw_syscalls/sys_exit")
int BPF_PROG(sys_exit_trace, long id, long ret) {
    u64 now = get_current_time_ns();
    u32 pid = bpf_get_current_pid_tgid();
    u32 tid = pid & 0xffffffff;
    u32 tgid = pid >> 32;
    u32 cpu = bpf_get_smp_processor_id();

    u64 key = (u64)tid << 32 | (u32)id;
    u64 *start_time = bpf_map_lookup_elem(&syscall_start, &key);
    
    if (start_time && *start_time > 0) {
        u64 delta = now - *start_time;
        
        struct syscall_event event = {};
        event.timestamp = now;
        event.pid = tid;
        event.tgid = tgid;
        event.cpu = cpu;
        event.syscall_nr = id;
        event.duration_ns = delta;
        event.ret = ret;
        bpf_get_current_comm(&event.comm, sizeof(event.comm));
        
        bpf_perf_event_output(ctx, &syscall_events, BPF_F_CURRENT_CPU, &event, sizeof(event));
        bpf_map_delete_elem(&syscall_start, &key);
    }

    return 0;
}

SEC("kprobe/__x64_sys_mmap")
int BPF_PROG(mmap_enter, struct pt_regs *regs) {
    u64 now = get_current_time_ns();
    u32 pid = bpf_get_current_pid_tgid();
    u32 tid = pid & 0xffffffff;
    u32 tgid = pid >> 32;
    u32 cpu = bpf_get_smp_processor_id();
    
    unsigned long size = PT_REGS_PARM2(regs);
    unsigned long addr = PT_REGS_PARM1(regs);

    struct mem_event event = {};
    event.timestamp = now;
    event.pid = tid;
    event.tgid = tgid;
    event.cpu = cpu;
    event.addr = addr;
    event.size = size;
    event.event_type = EVENT_MEM_ALLOC;
    bpf_get_current_comm(&event.comm, sizeof(event.comm));
    
    bpf_perf_event_output(ctx, &mem_events, BPF_F_CURRENT_CPU, &event, sizeof(event));

    return 0;
}

SEC("kprobe/__x64_sys_munmap")
int BPF_PROG(munmap_enter, struct pt_regs *regs) {
    u64 now = get_current_time_ns();
    u32 pid = bpf_get_current_pid_tgid();
    u32 tid = pid & 0xffffffff;
    u32 tgid = pid >> 32;
    u32 cpu = bpf_get_smp_processor_id();
    
    unsigned long size = PT_REGS_PARM2(regs);
    unsigned long addr = PT_REGS_PARM1(regs);

    struct mem_event event = {};
    event.timestamp = now;
    event.pid = tid;
    event.tgid = tgid;
    event.cpu = cpu;
    event.addr = addr;
    event.size = size;
    event.event_type = EVENT_MEM_FREE;
    bpf_get_current_comm(&event.comm, sizeof(event.comm));
    
    bpf_perf_event_output(ctx, &mem_events, BPF_F_CURRENT_CPU, &event, sizeof(event));

    return 0;
}

SEC("kprobe/__x64_sys_brk")
int BPF_PROG(brk_enter, struct pt_regs *regs) {
    u64 now = get_current_time_ns();
    u32 pid = bpf_get_current_pid_tgid();
    u32 tid = pid & 0xffffffff;
    u32 tgid = pid >> 32;
    u32 cpu = bpf_get_smp_processor_id();
    
    unsigned long addr = PT_REGS_PARM1(regs);

    struct mem_event event = {};
    event.timestamp = now;
    event.pid = tid;
    event.tgid = tgid;
    event.cpu = cpu;
    event.addr = addr;
    event.size = 0;
    event.event_type = EVENT_MEM_ALLOC;
    bpf_get_current_comm(&event.comm, sizeof(event.comm));
    
    bpf_perf_event_output(ctx, &mem_events, BPF_F_CURRENT_CPU, &event, sizeof(event));

    return 0;
}

SEC("perf_event")
int cpu_sample_trace(struct bpf_perf_event_data *ctx) {
    u64 now = get_current_time_ns();
    u32 pid = bpf_get_current_pid_tgid();
    u32 tid = pid & 0xffffffff;
    u32 tgid = pid >> 32;
    u32 cpu = bpf_get_smp_processor_id();

    struct task_struct *task = (struct task_struct *)bpf_get_current_task();
    if (!task) return 0;

    struct cpu_sample sample = {};
    sample.timestamp = now;
    sample.pid = tid;
    sample.tgid = tgid;
    sample.cpu = cpu;
    sample.user_time_ns = BPF_CORE_READ(task, utime);
    sample.system_time_ns = BPF_CORE_READ(task, stime);
    sample.total_time_ns = sample.user_time_ns + sample.system_time_ns;
    sample.vsz = BPF_CORE_READ(task, mm, total_vm) * PAGE_SIZE;
    sample.rss = BPF_CORE_READ(task, mm, rss_stat[MM_FILEPAGES].counter) * PAGE_SIZE +
                BPF_CORE_READ(task, mm, rss_stat[MM_ANONPAGES].counter) * PAGE_SIZE;
    bpf_get_current_comm(&sample.comm, sizeof(sample.comm));

    bpf_perf_event_output(ctx, &cpu_events, BPF_F_CURRENT_CPU, &sample, sizeof(sample));

    struct process_info *pinfo = bpf_map_lookup_elem(&process_map, &tgid);
    if (pinfo) {
        pinfo->user_cpu_time = sample.user_time_ns;
        pinfo->sys_cpu_time = sample.system_time_ns;
        pinfo->total_cpu_time = sample.total_time_ns;
        pinfo->total_memory = sample.vsz;
        pinfo->rss_memory = sample.rss;
    } else {
        struct process_info new_info = {};
        bpf_get_current_comm(&new_info.comm, sizeof(new_info.comm));
        new_info.user_cpu_time = sample.user_time_ns;
        new_info.sys_cpu_time = sample.system_time_ns;
        new_info.total_cpu_time = sample.total_time_ns;
        new_info.total_memory = sample.vsz;
        new_info.rss_memory = sample.rss;
        bpf_map_update_elem(&process_map, &tgid, &new_info, BPF_ANY);
    }

    return 0;
}
