/// <reference types="vite/client" />

// Vite 环境类型声明（官方模板自带）。
// 作用：让 TS 认识 *.css / import.meta.env / 静态资源等。
// 缺这个文件时，干净环境（CI）会报 TS2882:
//   "Cannot find module or type declarations for side-effect import of './index.css'"
