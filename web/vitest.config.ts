import { defineConfig } from 'vitest/config'

// 前端单测：纯逻辑优先（路由/i18n/types），不依赖 DOM 渲染。
// 组件测试（@testing-library/react + jsdom）后续按需加 environment: 'jsdom'。
export default defineConfig({
  test: {
    environment: 'node',
    include: ['src/**/*.test.ts'],
  },
})
