import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

/**
 * 合并 Tailwind 类名：clsx 处理条件，twMerge 消解冲突（如 px-2 与 px-4 只留后者）。
 *
 * 所有组件的 className 都走它，不要手写字符串拼接。
 *
 * @param inputs 类名、条件对象或数组
 * @returns 合并后的类名字符串
 */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}
