import { type Node, parse, SyntaxKind, visitChildren } from '@typespec/compiler/ast'

export function declaredOperationIds(source: string): string[] {
  const ids: string[] = []
  function visit(node: Node): void {
    if (node.kind === SyntaxKind.OperationStatement) {
      for (const { target, arguments: args } of node.decorators) {
        const name = target.kind === SyntaxKind.Identifier ? target.sv : target.id.sv
        if (name === 'operationId' && args[0]?.kind === SyntaxKind.StringLiteral) {
          ids.push(args[0].value)
        }
      }
    }
    visitChildren(node, visit)
  }
  visit(parse(source))
  return ids
}

/** 個別のモデルはペイロードだけを宣言できる。発生時刻は共通のエンベロープが持つ。 */
export function declaredEventModels(source: string): string[] {
  const names: string[] = []
  function visit(node: Node): void {
    if (node.kind === SyntaxKind.ModelStatement) names.push(node.id.sv)
    visitChildren(node, visit)
  }
  visit(parse(source))
  return names
}
