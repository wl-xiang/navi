import type { Plugin } from 'vite'

export function extractFunctions(text: string, name: string): string[]
export function oklchToRgbValues(l: number, c: number, h: number, alpha?: number): { r: number; g: number; b: number; alpha: number }
export function formatOklchRgba(v: { r: number; g: number; b: number; alpha: number }): string
export function parseStaticOklch(fn: string): { r: number; g: number; b: number; alpha: number } | null
export function replaceOklchFunctions(value: string): string
export function convertCssForChrome84(cssText: string): string
export function chrome84CssPlugin(): Plugin
