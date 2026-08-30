import clsx, { type ClassValue } from 'clsx'

/** cn merges conditional class names. */
export function cn(...inputs: ClassValue[]): string {
  return clsx(inputs)
}
