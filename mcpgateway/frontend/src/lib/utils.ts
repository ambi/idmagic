import { type ClassNameValue, twMerge } from 'tailwind-merge'

export function cn(...inputs: ClassNameValue[]) {
  return twMerge(...inputs)
}

/** words は、空白かコンマで区切った入力を並びにする。 */
export const words = (text: string): string[] => text.split(/[\s,]+/).filter(Boolean)
