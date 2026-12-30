import { defineDictionary } from '../lib/i18n'

// WAG の発行元の詳細とエージェントの資格情報の画面が、同じ部品で示す対応付けの文言である。
export const wagAgentLinksDictionary = defineDictionary(
  {
    cancel: 'キャンセル',
    links: 'エージェントへの対応付け',
    linksHelpProvider:
      'この発行元の個体を、どのエージェントとして扱うかを決めます。個別の対応付けを条件より優先します。どれにも一致しない個体と、二つ以上の条件に一致する個体は拒否します。',
    linksHelpAgent:
      '外部の基盤で動く個体を、クライアントや鍵を登録せずに、このエージェントとして扱います。割り当て、停止、ガードレール、監査はこのエージェントのものを使います。',
    linksLoading: '対応付けを読み込んでいます…',
    linksLoadFailed: '対応付けを読み込めませんでした。',
    retry: '再試行',
    linksEmpty: '対応付けはまだありません。',
    linkKind: '選び方',
    linkIndividual: '個別',
    linkCondition: '条件',
    linkTarget: '対象',
    linkEvery: '発行元のすべての個体',
    linkAgent: 'エージェント',
    linkProvider: 'WAG 発行元',
    linkAgentDeleted: 'なし（エージェントは削除済み）',
    addLink: '対応付けを追加',
    selectAgent: 'エージェントを選択',
    selectProvider: '発行元を選択',
    noProviders: 'WAG 発行元がまだありません。',
    addProvider: 'WAG の発行元を登録',
    individualValue: '個体の値（{claim} クレーム）',
    individualValueHelp: '値が完全に一致する一つの個体だけを対象にします。',
    conditions: '条件（1 行に一つの「クレーム名=値」）',
    conditionsHelp:
      '署名済みの文字列クレームのすべてに完全一致する個体を対象にします。8 個まで指定できます。',
    invalidConditions:
      '1 行に一つずつ「クレーム名=値」の形で、8 個まで入力してください。同じ名前は重ねられず、nickname、iss、aud、jti、scope は使えません。',
    everyWarning:
      '条件が空なので、この発行元が署名したすべての個体を、選んだエージェントとして扱います。',
    linkSaved: '対応付けを保存しました。',
    linkDeleted: '対応付けを削除しました。',
    linkFailed: '対応付けを変更できませんでした。',
    delete: '削除',
    disableLinkTitle: '対応付けを無効にしますか？',
    disableLinkMessage: '「{target}」の個体を拒否します。発行済みのトークンも無効になります。',
    deleteLinkTitle: '対応付けを削除しますか？',
    deleteLinkMessage: '「{target}」の対応付けを削除します。発行済みのトークンも無効になります。',
    deleteIndividualWarning:
      '条件の対応付けに一致する個体は、削除の後、その条件のエージェントとして動けるようになります。この個体を止めるには、削除せずに無効にしてください。',
    unlinked: '対応先のない個体',
    unlinkedHelp: '直近の交換のうち、対応付けがないために拒否した、署名を検証済みの個体です。',
    unlinkedEmpty: '直近の交換に、対応先のない個体はありません。',
    unlinkedUnavailable:
      '直近の交換の記録を読めないため、対応先のない個体を示せません。対応付けの操作は使えます。',
    linkThis: '対応付ける',
    enabled: '有効',
    disabled: '無効',
    status: '状態',
    enable: '有効化',
    disable: '無効化',
  },
  {
    cancel: 'Cancel',
    links: 'Links to agents',
    linksHelpProvider:
      'Decide which agent each individual from this issuer acts as. Individual links take precedence over conditions. Individuals that match no link, or more than one condition, are refused.',
    linksHelpAgent:
      'Treat individuals running on an external platform as this agent, without registering a client or key. The assignments, stopping, guardrails and audit of this agent apply.',
    linksLoading: 'Loading links…',
    linksLoadFailed: "Couldn't load the links.",
    retry: 'Retry',
    linksEmpty: 'No links yet.',
    linkKind: 'Selected by',
    linkIndividual: 'Individual',
    linkCondition: 'Condition',
    linkTarget: 'Target',
    linkEvery: 'Every individual from the issuer',
    linkAgent: 'Agent',
    linkProvider: 'WAG provider',
    linkAgentDeleted: 'None (the agent was deleted)',
    addLink: 'Add link',
    selectAgent: 'Select an agent',
    selectProvider: 'Select a provider',
    noProviders: 'No WAG providers yet.',
    addProvider: 'Register a WAG provider',
    individualValue: 'Individual value ({claim} claim)',
    individualValueHelp: 'Matches only the one individual with exactly this value.',
    conditions: 'Conditions (one claim=value per line)',
    conditionsHelp:
      'Matches individuals whose signed string claims equal all of these values. Up to 8 conditions.',
    invalidConditions:
      'Enter up to 8 conditions, one claim=value per line. Names cannot repeat, and nickname, iss, aud, jti and scope cannot be used.',
    everyWarning:
      'No conditions are set, so every individual this issuer signs for will act as the selected agent.',
    linkSaved: 'The link has been saved.',
    linkDeleted: 'The link has been deleted.',
    linkFailed: "Couldn't change the link.",
    delete: 'Delete',
    disableLinkTitle: 'Disable this link?',
    disableLinkMessage:
      'Individuals matching “{target}” will be refused. Tokens already issued also become inactive.',
    deleteLinkTitle: 'Delete this link?',
    deleteLinkMessage:
      'The link for “{target}” will be deleted. Tokens already issued also become inactive.',
    deleteIndividualWarning:
      'If this individual matches a condition link, it can act as that agent after the deletion. To stop the individual, disable the link instead of deleting it.',
    unlinked: 'Individuals without an agent',
    unlinkedHelp:
      'Individuals with verified signatures that were refused in recent exchanges because no link matched.',
    unlinkedEmpty: 'No individuals without an agent in recent exchanges.',
    unlinkedUnavailable:
      "Couldn't read recent exchanges, so individuals without an agent aren't shown. You can still manage links.",
    linkThis: 'Link',
    enabled: 'Enabled',
    disabled: 'Disabled',
    status: 'Status',
    enable: 'Enable',
    disable: 'Disable',
  },
)
