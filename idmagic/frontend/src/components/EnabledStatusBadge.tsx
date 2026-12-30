// EnabledStatusBadge は enabled/disabled の二状態を出す。信頼バンドルとバインディングは
// 同じライフサイクルの形をしているので、片方に名前を寄せず状態そのものを名前にする。
export function EnabledStatusBadge({
  status,
  t,
}: {
  status: 'enabled' | 'disabled'
  t: { statusEnabled: string; statusDisabled: string }
}) {
  return (
    <span
      className={
        status === 'enabled'
          ? 'rounded-full bg-emerald-50 px-2 py-0.5 text-[0.68rem] font-bold text-emerald-700'
          : 'rounded-full bg-slate-100 px-2 py-0.5 text-[0.68rem] font-bold text-slate-500'
      }
    >
      {status === 'enabled' ? t.statusEnabled : t.statusDisabled}
    </span>
  )
}
