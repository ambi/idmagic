namespace IdMagic.Contract {

union McpAssignmentSubject {
  "agent",
  "user",
  "group",
  "wag_policy",
}

@doc("接続先の利用を利用者、Group、Agent または WAG 発行ポリシーに割り当てる。")
model McpAssignment {
  resource_type: "idmagic_mcp_operation";
  @minLength(1)
  @maxLength(256)
  resource_id: string;
  relation: "use";
  subject_type: McpAssignmentSubject;
  @minLength(1)
  @maxLength(256)
  subject_id: string;
  @doc("Group への割当では member を指定する。")
  subject_relation?: "member";
  @doc("許すスコープ。省くと、接続先の「すべて」のスコープを許す。空の一覧は受け付けない。")
  @minItems(1)
  @maxItems(100)
  scopes?: string[];
}

@doc("接続先の利用割当の追加と取消。追加は、同じ主体の既存の割当のスコープを置き換える。同じ割当を両方に含む変更は拒否する。")
model McpAssignmentWriteRequest {
  writes?: McpAssignment[];
  deletes?: McpAssignment[];
}

@doc("利用者か Agent の現在の割当が接続先の利用を許すか確かめる。")
model McpAssignmentCheckRequest {
  resource_type: "idmagic_mcp_operation";
  @minLength(1)
  @maxLength(256)
  resource_id: string;
  relation: "use";
  subject_type: "agent" | "user" | "wag_policy";
  @minLength(1)
  @maxLength(256)
  subject_id: string;
  actor_chain?: McpAssignmentActor[];
  @doc("確かめるスコープ。省くと、「すべて」のスコープを許す割当があるかを確かめる。")
  scope?: string;
}

model McpAssignmentActor {
  type: "agent";
  @minLength(1)
  @maxLength(256)
  id: string;
}

model McpAssignmentCheckResult {
  permitted: boolean;
  reasons: string[];
}

@doc("接続先の利用割当の指定が不正である。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:relation_tuple_invalid` である。")
model RelationTupleInvalidError is ProblemDetails;


@doc("RelationTuple を書き込んだ。個々の三つ組は監査証跡に写さず、件数と一貫性トークンだけを残す。")
model RelationTupleWritten {
  occurredAt: utcDateTime;
  tenantId: string;
  writtenCount: int32;
  consistency: string;
}


@doc("RelationTuple を削除した。オブジェクト単位の連鎖する削除も、このイベントで記録する。")
model RelationTupleDeleted {
  occurredAt: utcDateTime;
  tenantId: string;
  deletedCount: int32;
  consistency: string;
}


@doc("CheckAccess が判定を下した。リソースの識別子は SHA-256 の先頭 16 桁の 16 進数に縮め、サブジェクトの識別子も三つ組の内容も残さない。")
model FgaCheckEvaluated {
  occurredAt: utcDateTime;
  tenantId: string;
  resourceType: string;
  resourceIdDigest: string;
  relation: string;
  permitted: boolean;
  modelVersion: int32;
  @doc("たどった経路の要約。リレーションの名前だけからなる。")
  relationPath: string[];
  @doc("拒否した規則。`permitted` が true のときは空である。")
  reasons: string[];
  @doc("委任の連鎖の段数。0 は直接のアクセスを表す。監査の `delegation.depth` の軸に使う。参加者そのものは含めない。このモジュールは主体の識別子を監査証跡に写さず、連鎖は、それを確立した OAuth2 の TokenExchanged を通じて関連付ける（REQ-AUDIT-006）。")
  actorChainDepth: int32;
}

}
