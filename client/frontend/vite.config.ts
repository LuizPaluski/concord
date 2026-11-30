import {defineConfig} from 'vite'
import {svelte} from '@sveltejs/vite-plugin-svelte'
import pkg from '../package.json'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [svelte()],
  define: { __VERSION__: JSON.stringify(pkg.version) },
})
