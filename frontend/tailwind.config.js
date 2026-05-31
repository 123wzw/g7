/** @type {import('tailwindcss').Config} */
module.exports = {
  content: [
    "./src/**/*.{js,jsx,ts,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        'profiler-dark': '#0f172a',
        'profiler-card': '#1e293b',
        'profiler-border': '#334155',
        'profiler-accent': '#3b82f6',
      }
    },
  },
  plugins: [],
}
