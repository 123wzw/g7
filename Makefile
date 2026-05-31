.PHONY: all build ebpf backend wasm frontend clean run

all: build

ebpf:
	clang -O2 -target bpf -D__TARGET_ARCH_x86 -I/usr/include/x86_64-linux-gnu -I. -c ebpf/profiler.bpf.c -o ebpf/profiler.bpf.o
	go run github.com/cilium/ebpf/cmd/bpf2go -cc clang -target amd64 bpf ebpf/profiler.bpf.c -- -I/usr/include -I./ebpf

wasm:
	cd wasm && wasm-pack build --target web --out-dir pkg

backend:
	cd backend && go build -o ../bin/profiler-server ./cmd/server

frontend:
	cd frontend && npm install && npm run build

build: ebpf wasm backend frontend

run-backend:
	sudo ./bin/profiler-server

run-frontend:
	cd frontend && npm start

clean:
	rm -f ebpf/*.o ebpf/*_bpf*.go bin/*
	rm -rf wasm/pkg
	rm -rf frontend/build
