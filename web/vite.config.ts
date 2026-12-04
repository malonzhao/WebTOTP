import { defineConfig, loadEnv } from 'vite';
import react from '@vitejs/plugin-react';

/** 第三方包名到产物分块名的映射。 */
const vendorChunks: Record<string, string> = {
  react: 'react',
  'react-dom': 'react',
  scheduler: 'react',
  'react-router': 'router',
  'react-router-dom': 'router',
  i18next: 'i18n',
  'react-i18next': 'i18n',
};

/** 从模块路径中取出最内层 node_modules 下的包名，非依赖模块返回 undefined。 */
function packageName(id: string): string | undefined {
  const segments = id.replace(/\\/g, '/').split('/');
  const index = segments.lastIndexOf('node_modules');
  if (index < 0 || index + 1 >= segments.length) {
    return undefined;
  }
  const name = segments[index + 1];
  return name.startsWith('@') ? `${name}/${segments[index + 2] ?? ''}` : name;
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');

  return {
    plugins: [react()],
    server: {
      host: env.VITE_DEV_HOST || 'localhost',
      port: 5173,
      proxy: {
        '/api': {
          target: env.VITE_API_PROXY_TARGET ?? 'http://localhost:8080',
          changeOrigin: true,
        },
      },
    },
    build: {
      rollupOptions: {
        output: {
          manualChunks(id: string) {
            const name = packageName(id);
            return name === undefined ? undefined : vendorChunks[name];
          },
        },
      },
    },
  };
});
