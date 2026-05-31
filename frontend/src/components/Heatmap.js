import React, { useState, useEffect, useRef } from 'react';
import * as d3 from 'd3';

function getLoadColor(load) {
  const normalized = Math.min(Math.max(load, 0), 100) / 100;
  
  const r = Math.floor(30 + normalized * 200);
  const g = Math.floor(150 - normalized * 120);
  const b = Math.floor(200 - normalized * 180);
  
  return `rgb(${r}, ${g}, ${b})`;
}

export default function Heatmap({ data, title = 'CPU Core Load Heatmap' }) {
  const svgRef = useRef(null);
  const containerRef = useRef(null);
  const [tooltip, setTooltip] = useState(null);
  const [dimensions, setDimensions] = useState({ width: 800, height: 400 });

  const margin = { top: 40, right: 30, bottom: 50, left: 50 };

  useEffect(() => {
    function updateDimensions() {
      if (containerRef.current) {
        setDimensions({
          width: containerRef.current.clientWidth - 32,
          height: Math.max(200, 40 + (data?.cpu_count || 8) * 30),
        });
      }
    }

    updateDimensions();
    window.addEventListener('resize', updateDimensions);
    return () => window.removeEventListener('resize', updateDimensions);
  }, [data]);

  useEffect(() => {
    if (!data || !data.data || data.data.length === 0 || !svgRef.current) return;

    const svg = d3.select(svgRef.current);
    svg.selectAll('*').remove();

    const width = dimensions.width - margin.left - margin.right;
    const height = dimensions.height - margin.top - margin.bottom;

    const g = svg.append('g')
      .attr('transform', `translate(${margin.left},${margin.top})`);

    const times = [...new Set(data.data.map(d => d.time))].sort((a, b) => a - b);
    const cpus = d3.range(0, data.cpu_count);

    const x = d3.scaleBand()
      .domain(times)
      .range([0, width])
      .padding(0.05);

    const y = d3.scaleBand()
      .domain(cpus)
      .range([0, height])
      .padding(0.1);

    const dataMap = new Map();
    data.data.forEach(d => {
      dataMap.set(`${d.cpu}-${d.time}`, d.load);
    });

    const tooltipDiv = d3.select('body')
      .append('div')
      .attr('class', 'flamegraph-tooltip')
      .style('opacity', 0);

    g.selectAll('.heatmap-cell')
      .data(times.flatMap(time => 
        cpus.map(cpu => ({ time, cpu, load: dataMap.get(`${cpu}-${time}`) || 0 }))
      ))
      .enter()
      .append('rect')
      .attr('class', 'heatmap-cell')
      .attr('x', d => x(d.time))
      .attr('y', d => y(d.cpu))
      .attr('width', x.bandwidth())
      .attr('height', y.bandwidth())
      .attr('fill', d => getLoadColor(d.load))
      .attr('rx', 2)
      .attr('ry', 2)
      .on('mouseover', function(event, d) {
        d3.select(this)
          .style('stroke', '#fff')
          .style('stroke-width', 2);
        
        const timeStr = new Date(d.time).toLocaleTimeString();
        tooltipDiv
          .style('opacity', 1)
          .html(`
            <div><strong>CPU ${d.cpu}</strong></div>
            <div>Time: ${timeStr}</div>
            <div>Load: ${d.load.toFixed(1)}%</div>
          `)
          .style('left', (event.pageX + 10) + 'px')
          .style('top', (event.pageY - 10) + 'px');
      })
      .on('mousemove', function(event) {
        tooltipDiv
          .style('left', (event.pageX + 10) + 'px')
          .style('top', (event.pageY - 10) + 'px');
      })
      .on('mouseout', function() {
        d3.select(this)
          .style('stroke', null)
          .style('stroke-width', null);
        
        tooltipDiv.style('opacity', 0);
      });

    const xAxis = d3.axisBottom(x)
      .tickValues(times.filter((_, i) => i % Math.ceil(times.length / 10) === 0))
      .tickFormat(d => new Date(d).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }));

    g.append('g')
      .attr('transform', `translate(0,${height})`)
      .call(xAxis)
      .selectAll('text')
      .attr('fill', '#94a3b8')
      .style('font-size', '10px')
      .attr('transform', 'rotate(-45)')
      .style('text-anchor', 'end');

    g.selectAll('.domain, .tick line')
      .attr('stroke', '#475569');

    const yAxis = d3.axisLeft(y)
      .tickFormat(d => `CPU ${d}`);

    g.append('g')
      .call(yAxis)
      .selectAll('text')
      .attr('fill', '#94a3b8')
      .style('font-size', '10px');

    g.selectAll('.domain, .tick line')
      .attr('stroke', '#475569');

    g.append('text')
      .attr('transform', 'rotate(-90)')
      .attr('y', 0 - margin.left)
      .attr('x', 0 - (height / 2))
      .attr('dy', '1em')
      .style('text-anchor', 'middle')
      .style('fill', '#94a3b8')
      .style('font-size', '12px')
      .text('CPU Core');

    g.append('text')
      .attr('transform', `translate(${width/2}, ${height + 40})`)
      .style('text-anchor', 'middle')
      .style('fill', '#94a3b8')
      .style('font-size', '12px')
      .text('Time');

    const gradientData = [0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100];
    const legendWidth = 200;
    const legendHeight = 15;
    
    const legend = g.append('g')
      .attr('transform', `translate(${width - legendWidth - 10}, -25)`);

    legend.selectAll('.legend-rect')
      .data(gradientData)
      .enter()
      .append('rect')
      .attr('class', 'legend-rect')
      .attr('x', (d, i) => i * (legendWidth / gradientData.length))
      .attr('y', 0)
      .attr('width', legendWidth / gradientData.length)
      .attr('height', legendHeight)
      .attr('fill', d => getLoadColor(d));

    legend.append('text')
      .attr('x', 0)
      .attr('y', legendHeight + 12)
      .attr('fill', '#94a3b8')
      .style('font-size', '10px')
      .text('0%');

    legend.append('text')
      .attr('x', legendWidth)
      .attr('y', legendHeight + 12)
      .attr('fill', '#94a3b8')
      .style('font-size', '10px')
      .style('text-anchor', 'end')
      .text('100%');

    legend.append('text')
      .attr('x', legendWidth / 2)
      .attr('y', -5)
      .attr('fill', '#94a3b8')
      .style('font-size', '11px')
      .style('text-anchor', 'middle')
      .text('CPU Load');

    return () => {
      tooltipDiv.remove();
    };
  }, [data, dimensions]);

  if (!data || !data.data || data.data.length === 0) {
    return (
      <div className="bg-profiler-card rounded-lg p-6">
        <h2 className="text-xl font-semibold text-white mb-4">{title}</h2>
        <div className="flex items-center justify-center h-48 text-gray-400">
          Waiting for heatmap data...
        </div>
      </div>
    );
  }

  return (
    <div className="bg-profiler-card rounded-lg p-6">
      <div className="flex items-center justify-between mb-4">
        <h2 className="text-xl font-semibold text-white">{title}</h2>
        <div className="text-sm text-gray-400">
          {data.cpu_count} cores, {[...new Set(data.data.map(d => d.time))].length} time points
        </div>
      </div>
      <div ref={containerRef}>
        <svg
          ref={svgRef}
          width={dimensions.width}
          height={dimensions.height}
          className="w-full"
        />
      </div>
    </div>
  );
}
