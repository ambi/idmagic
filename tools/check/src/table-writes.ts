/**
 * sqlc のクエリ入力が明示的に書き込むテーブルを求め、データベース設計の所有モジュールと照合する。
 *
 * SQL は `sqlc parse` が返す PostgreSQL の構文木から読む。コメント、文字列、引用識別子、
 * スキーマ修飾、別名の区別は構文解析器に任せ、単語の照合では書き込み先を決めない。
 * 構文木の各ノードは型名を `tag` に持つので、文の種類はその値で見分ける。
 * sqlc が構文木へ変換しない文（MERGE など）は `tag` が `TODO` のノードになるため、
 * 書き込みなしとは扱わず診断にする。
 *
 * 判定するのは SQL に書いた直接の対象だけであり、外部キーの cascade、トリガー、関数の呼び出し、
 * `//sql:raw` の動的な SQL による書き込みは対象外である。
 */

import { SHARED_INFRASTRUCTURE_OWNER } from './schema-tables.ts'

export type SqlStatement = {
  text: string
  tree: unknown
}

export type WriteOperation = 'insert' | 'update' | 'delete' | 'truncate'

export type TableWrite = {
  query: string
  operation: WriteOperation
  table: string
  /** 書き込む列の昇順。行を消す操作は列を限定しないので `*` とする。 */
  columns: string[]
}

/** クエリ入力を置いたパッケージの分類。テーブルの所有者と照合する名前を決める。 */
export type QueryWriter =
  | { kind: 'module'; name: string }
  | { kind: 'shared' }
  | { kind: 'composition' }

export type QueryInput = {
  path: string
  writer: QueryWriter
  writes: readonly TableWrite[]
}

export type TableWriteViolation = {
  id: string
  debtId: string
  kind: 'table-write'
  sourceModule: string
  targetModule: string
  path: string
  message: string
}

const ALL_COLUMNS = '*'

/** `sqlc parse` で SQL を文ごとの構文木にする。構文の誤りは例外にする。 */
export async function parseSql(sql: string): Promise<SqlStatement[]> {
  return (await parseLocatedSql(sql)).map(({ text, tree }) => ({ text, tree }))
}

/**
 * 複数のクエリ入力を一度の `sqlc parse` で読み、文をファイルへ振り分ける。
 * 起動はプロセスの生成を伴うため、ファイルごとには呼ばない。
 * 連結した入力が解析できないときだけ、ファイルごとに読み直して誤りのあるファイルを示す。
 */
export async function parseSqlFiles(
  files: readonly { path: string; sql: string }[],
): Promise<Map<string, SqlStatement[]>> {
  const separator = '\n;\n'
  const ranges: { path: string; start: number; end: number }[] = []
  let offset = 0
  for (const file of files) {
    const length = Buffer.byteLength(file.sql)
    ranges.push({ path: file.path, start: offset, end: offset + length })
    offset += length + Buffer.byteLength(separator)
  }
  let statements: LocatedStatement[]
  try {
    statements = await parseLocatedSql(files.map((file) => file.sql).join(separator))
  } catch (error) {
    for (const file of files) {
      await parseLocatedSql(file.sql).catch((fileError: Error) => {
        throw new Error(`${file.path}: ${fileError.message}`)
      })
    }
    throw error
  }
  const byPath = new Map(files.map((file): [string, SqlStatement[]] => [file.path, []]))
  for (const statement of statements) {
    // 文の開始位置は直前の `;` の直後なので区切りの中に入りうる。終了位置で所属を決める。
    const range = ranges.find((r) => statement.end > r.start && statement.end <= r.end)
    if (!range) continue
    byPath.get(range.path)!.push({ text: statement.text, tree: statement.tree })
  }
  return byPath
}

type LocatedStatement = SqlStatement & { end: number }

// 一回の CLI 実行の中で、同じ SQL の解析を共有する。ソース本文をキーにし、検査結果は永続化しない。
const parsedSql = new Map<string, Promise<LocatedStatement[]>>()

async function parseLocatedSql(sql: string): Promise<LocatedStatement[]> {
  let pending = parsedSql.get(sql)
  if (!pending) {
    pending = runSqlParser(sql)
    parsedSql.set(sql, pending)
  }
  try {
    // 呼び出し元による構文木の変更を、次の解析や別の検査へ伝えない。
    return structuredClone(await pending)
  } catch (error) {
    if (parsedSql.get(sql) === pending) parsedSql.delete(sql)
    throw error
  }
}

async function runSqlParser(sql: string): Promise<LocatedStatement[]> {
  const child = Bun.spawn(['sqlc', 'parse', '--dialect', 'postgresql'], {
    stdin: new TextEncoder().encode(sql),
    stdout: 'pipe',
    stderr: 'pipe',
  })
  const [stdout, stderr, exitCode] = await Promise.all([
    new Response(child.stdout).text(),
    new Response(child.stderr).text(),
    child.exited,
  ])
  if (exitCode !== 0) throw new Error(`sqlc parse: ${stderr.trim()}`)
  const bytes = Buffer.from(sql)
  // 出力は文ごとの `RawStmt` の配列で、位置と長さは入力のバイト数で数える。
  // 末尾の `;` がない最後の文は長さが 0 になるので、入力の終わりまでを文とする。
  const raws = JSON.parse(stdout) as {
    ast: { stmt: unknown; stmt_location: number; stmt_len: number }
  }[]
  return raws.map(({ ast }) => {
    const end = ast.stmt_len === 0 ? bytes.length : ast.stmt_location + ast.stmt_len
    return { text: bytes.subarray(ast.stmt_location, end).toString(), tree: ast.stmt, end }
  })
}

/** スキーマの `CREATE TABLE` から、テーブルごとの列を宣言順に読む。 */
export function schemaColumns(statements: readonly SqlStatement[]): Map<string, string[]> {
  const tables = new Map<string, string[]>()
  for (const { tree } of statements) {
    if (!isNode(tree, 'CreateTableStmt') || !isRecord(tree.name)) continue
    const name = tree.name.name
    if (typeof name !== 'string') continue
    tables.set(
      name,
      listItems(tree.cols).flatMap((column) =>
        isNode(column, 'ColumnDef') && typeof column.colname === 'string' ? [column.colname] : [],
      ),
    )
  }
  return tables
}

/** 文ごとの書き込み先と、抽出できなかった理由を返す。 */
export function extractTableWrites(
  statements: readonly SqlStatement[],
  columnsByTable: ReadonlyMap<string, readonly string[]>,
): { writes: TableWrite[]; diagnostics: string[] } {
  const writes: TableWrite[] = []
  const diagnostics: string[] = []
  statements.forEach((statement, index) => {
    const query = statement.text.match(/--\s*name:\s*(\S+)/)?.[1] ?? `statement ${index + 1}`
    const visit = (node: unknown): void => {
      if (Array.isArray(node)) {
        node.forEach(visit)
        return
      }
      if (!isRecord(node)) return
      for (const target of writeTargets(node)) {
        const table = resolveTable(target.relation, columnsByTable)
        if (typeof table !== 'string') {
          diagnostics.push(`${query}: ${table.problem}`)
          continue
        }
        const columns =
          target.columns === 'all-declared'
            ? [...(columnsByTable.get(table) ?? [])]
            : target.columns
        writes.push({
          query,
          operation: target.operation,
          table,
          columns: [...new Set(columns)].sort(),
        })
      }
      if (isNode(node, 'CommonTableExpr') && isNode(node.ctequery, UNCONVERTED)) {
        diagnostics.push(
          `${query}: the SQL parser does not expose a CTE statement; table writes cannot be extracted`,
        )
      }
      Object.values(node).forEach(visit)
    }
    if (isNode(statement.tree, UNCONVERTED)) {
      diagnostics.push(
        `${query}: the SQL parser does not expose this statement; table writes cannot be extracted`,
      )
      return
    }
    visit(statement.tree)
  })
  return {
    writes: writes.sort((left, right) =>
      `${left.query}\0${left.table}\0${left.operation}`.localeCompare(
        `${right.query}\0${right.table}\0${right.operation}`,
      ),
    ),
    diagnostics,
  }
}

/** 書き込みを所有者と照合する。所有者のないテーブルは違反ではなく診断にする。 */
export function tableWriteViolations(
  inputs: readonly QueryInput[],
  owners: ReadonlyMap<string, string>,
): { violations: TableWriteViolation[]; diagnostics: string[] } {
  const violations: TableWriteViolation[] = []
  const diagnostics: string[] = []
  for (const input of inputs) {
    const writerName = writerDisplayName(input.writer)
    const ownedName =
      input.writer.kind === 'module'
        ? input.writer.name
        : input.writer.kind === 'shared'
          ? SHARED_INFRASTRUCTURE_OWNER
          : undefined
    for (const write of input.writes) {
      const owner = owners.get(write.table)
      if (!owner) {
        diagnostics.push(
          `${input.path}: ${write.query} writes ${write.table}, which has no owning module`,
        )
        continue
      }
      if (owner === ownedName) continue
      violations.push({
        id: [
          'table-write',
          writerName,
          input.path,
          write.query,
          write.operation,
          write.table,
          write.columns.join(','),
        ].join(':'),
        debtId: `table-write:${writerName}->${owner}`,
        kind: 'table-write',
        sourceModule: writerName,
        targetModule: owner,
        path: `${input.path}#${write.query}`,
        message: `${writerName} ${write.operation}s ${write.table} owned by ${owner} in ${input.path} ${write.query}`,
      })
    }
  }
  return { violations, diagnostics }
}

function writerDisplayName(writer: QueryWriter): string {
  if (writer.kind === 'module') return writer.name
  return writer.kind === 'shared' ? 'shared' : 'System'
}

type WriteTarget = {
  operation: WriteOperation
  relation: unknown
  columns: string[] | 'all-declared'
}

/** 書き込み文のノードなら、その対象を返す。フィールド名は sqlc の ast パッケージの型に対応する。 */
function writeTargets(node: Record<string, unknown>): WriteTarget[] {
  if (isNode(node, 'InsertStmt')) {
    const declared = names(listItems(node.cols))
    const updated = isNode(node.on_conflict_clause, 'OnConflictClause')
      ? names(listItems(node.on_conflict_clause.target_list))
      : []
    return [
      {
        operation: 'insert',
        relation: node.relation,
        columns: declared.length === 0 ? 'all-declared' : [...declared, ...updated],
      },
    ]
  }
  if (isNode(node, 'TruncateStmt')) {
    return listItems(node.relations).map((relation) => ({
      operation: 'truncate',
      relation,
      columns: [ALL_COLUMNS],
    }))
  }
  if (isNode(node, 'DeleteStmt')) {
    return listItems(node.relations).map((relation) => ({
      operation: 'delete',
      relation,
      columns: [ALL_COLUMNS],
    }))
  }
  if (isNode(node, 'UpdateStmt')) {
    const columns = names(listItems(node.target_list))
    return listItems(node.relations).map((relation) => ({ operation: 'update', relation, columns }))
  }
  return []
}

function resolveTable(
  relation: unknown,
  columnsByTable: ReadonlyMap<string, readonly string[]>,
): string | { problem: string } {
  if (!isNode(relation, 'RangeVar') || typeof relation.relname !== 'string') {
    return { problem: 'a write target is not a plain table reference' }
  }
  const table = relation.relname
  // スキーマ修飾のない参照は、フィールドを持たないか空文字列になる。
  const schema =
    typeof relation.schemaname === 'string' && relation.schemaname !== ''
      ? relation.schemaname
      : undefined
  if (schema !== undefined && schema !== 'public') {
    return { problem: `write target ${schema}.${table} is outside the public schema` }
  }
  if (!columnsByTable.has(table)) {
    return { problem: `write target ${table} is not a table of the schema` }
  }
  return table
}

/** sqlc が構文木へ変換しないノードの `tag`。省略された節も同じ値になる。 */
const UNCONVERTED = 'TODO'

type Node = { tag: string; [field: string]: unknown }

function isNode(value: unknown, tag: string): value is Node {
  return isRecord(value) && value.tag === tag
}

function listItems(list: unknown): unknown[] {
  if (Array.isArray(list)) return list
  return isNode(list, 'List') && Array.isArray(list.items) ? list.items : []
}

function names(items: readonly unknown[]): string[] {
  return items.flatMap((item) =>
    isNode(item, 'ResTarget') && typeof item.name === 'string' ? [item.name] : [],
  )
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}
