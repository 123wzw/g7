import { useEffect, useRef, useState, useCallback } from 'react';

const WS_URL = process.env.REACT_APP_WS_URL || 'ws://localhost:8080/ws';

export function useWebSocket() {
  const wsRef = useRef(null);
  const [isConnected, setIsConnected] = useState(false);
  const [aggregatedData, setAggregatedData] = useState(null);
  const [stackSamples, setStackSamples] = useState({});
  const [lostSamples, setLostSamples] = useState(null);
  const [totalLost, setTotalLost] = useState(0);
  const [anomalyResult, setAnomalyResult] = useState(null);
  const [anomalyStacks, setAnomalyStacks] = useState({});
  const [error, setError] = useState(null);
  const messageHandlers = useRef({});
  const totalLostRef = useRef(0);

  const connect = useCallback(() => {
    try {
      const ws = new WebSocket(WS_URL);
      wsRef.current = ws;

      ws.onopen = () => {
        console.log('WebSocket connected');
        setIsConnected(true);
        setError(null);
      };

      ws.onmessage = (event) => {
        try {
          const message = JSON.parse(event.data);
          handleMessage(message);
        } catch (err) {
          console.error('Failed to parse WebSocket message:', err);
        }
      };

      ws.onerror = (err) => {
        console.error('WebSocket error:', err);
        setError('WebSocket connection error');
      };

      ws.onclose = () => {
        console.log('WebSocket disconnected');
        setIsConnected(false);
        setTimeout(() => {
          if (wsRef.current?.readyState !== WebSocket.OPEN) {
            connect();
          }
        }, 5000);
      };
    } catch (err) {
      setError('Failed to connect to WebSocket');
    }
  }, []);

  const disconnect = useCallback(() => {
    if (wsRef.current) {
      wsRef.current.close();
      wsRef.current = null;
    }
  }, []);

  const handleMessage = (message) => {
    const { type, data } = message;

    if (messageHandlers.current[type]) {
      messageHandlers.current[type](data);
    }

    switch (type) {
      case 'aggregated_data':
        setAggregatedData(data);
        break;
      case 'stack_samples':
        setStackSamples(data);
        break;
      case 'lost_samples':
        setLostSamples(data);
        const lostTotal =
          (data.kernel_stack || 0) +
          (data.kernel_cpu || 0) +
          (data.kernel_syscall || 0) +
          (data.kernel_mem || 0) +
          (data.user_stack || 0) +
          (data.user_cpu || 0) +
          (data.user_syscall || 0) +
          (data.user_mem || 0);
        totalLostRef.current += lostTotal;
        setTotalLost(totalLostRef.current);
        break;
      case 'anomaly_result':
        setAnomalyResult(data);
        if (data && data.anomalies) {
          const newAnomalyStacks = {};
          data.anomalies.forEach(a => {
            newAnomalyStacks[a.stack_hash] = a;
          });
          setAnomalyStacks(prev => ({ ...prev, ...newAnomalyStacks }));
        }
        break;
      case 'pong':
        break;
      default:
        break;
    }
  };

  const sendMessage = useCallback((type, data = {}) => {
    if (wsRef.current?.readyState === WebSocket.OPEN) {
      wsRef.current.send(JSON.stringify({ type, data }));
    }
  }, []);

  const on = useCallback((type, handler) => {
    messageHandlers.current[type] = handler;
    return () => {
      delete messageHandlers.current[type];
    };
  }, []);

  useEffect(() => {
    connect();
    return () => disconnect();
  }, [connect, disconnect]);

  return {
    isConnected,
    aggregatedData,
    stackSamples,
    lostSamples,
    totalLost,
    anomalyResult,
    anomalyStacks,
    error,
    sendMessage,
    on,
    connect,
    disconnect,
  };
}
