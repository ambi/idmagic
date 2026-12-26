import "@typespec/http";
import "@typespec/openapi";
import "@typespec/openapi3";
import "./modules/mcp-gateway/models.tsp";
import "./modules/mcp-gateway/main.tsp";

using TypeSpec.Http;

@doc("MCP Gateway の管理画面だけが呼ぶ API。安定性区分は internal で、互換性を約束せず、予告なく変更する。")
@service(#{ title: "MCP Gateway Management API" })
namespace McpGateway;
