import {defineConfig} from 'vite';
import vue from '@vitejs/plugin-vue';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig(({command}) => ({
  base: command === 'build' ? '/pelaporan/' : '/',
  plugins: [vue(), tailwindcss()],
  server: {proxy: {'/api': 'http://localhost:8080'}},
}));
