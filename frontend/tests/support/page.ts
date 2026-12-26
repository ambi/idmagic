// Page は、テストが画面へ行う操作の口である。Bun.WebView の使う部分だけを写してあり、
// 実ブラウザーの WebView と、ブラウザーなしの DomPage がどちらも満たす。
export interface Page {
  readonly url: string
  navigate(url: string): Promise<void>
  evaluate<T = unknown>(script: string): Promise<T>
  click(selector: string): Promise<void>
  type(text: string): Promise<void>
  press(key: string): Promise<void>
  close(): void
}
