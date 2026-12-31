/**
 * API が拒否した欄のエラー文。入力欄は `rejectedFieldProps` の `aria-describedby` でこの要素を参照する。
 * 送信の結果として一度だけ現れるので、入力中の検証の `FieldError` と違い `role="alert"` で通知する。
 */
export function RejectedFieldError({ id, message }: { id: string; message?: string }) {
  if (!message) return null
  return (
    <p id={id} role="alert" className="text-xs leading-5 text-destructive">
      {message}
    </p>
  )
}

/** 入力欄に渡す属性。エラー文がある間だけ、欄を不正と示してエラー文を参照する。 */
export function rejectedFieldProps(errorId: string, message?: string) {
  return message ? ({ 'aria-invalid': true, 'aria-describedby': errorId } as const) : {}
}
