const http = require("node:http");
const { isIPv4 } = require("node:net");

const address = process.argv[2];
const subnet = "172.30.47.";
if (!isIPv4(address) || !address.startsWith(subnet)) {
  throw new Error("Pass the local IPv4 address on 172.30.47.0/24.");
}

const allowedPosts = new Set([
  "/memos.api.AuthService/GetCurrentUser",
  "/memos.api.AuthService/SignIn",
  "/memos.api.AuthService/SignOut",
  "/memos.api.AuthService/RefreshToken",
  "/memos.api.InstanceService/GetInstanceProfile",
  "/memos.api.InstanceService/BatchGetInstanceSettings",
  "/memos.api.UserService/ListUserSettings",
  "/memos.api.VolunteerService/GetDashboard",
  "/memos.api.VolunteerService/GetHoursRecords",
  "/memos.api.VolunteerService/GetApprovedHours",
  "/memos.api.VolunteerService/ListHoursExports",
  "/memos.api.VolunteerService/ListReviewerCandidates",
  "/memos.api.VolunteerService/CreateHoursExport",
  "/memos.api.VolunteerService/ArchiveHoursExport",
  "/memos.api.VolunteerService/RestoreHoursExport",
]);

const gateway = http.createServer((request, response) => {
  const peer = request.socket.remoteAddress;
  if (!isIPv4(peer) || !peer.startsWith(subnet)) {
    request.socket.destroy();
    return;
  }
  const path = request.url.split("?", 1)[0];
  if (request.method !== "GET" && request.method !== "HEAD" && !(request.method === "POST" && allowedPosts.has(path))) {
    request.resume();
    response.writeHead(403, { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" });
    response.end(JSON.stringify({ code: "permission_denied", message: "局域网演示仅开放工时导出、归档和恢复操作。" }));
    return;
  }
  const upstream = http.request({
    hostname: "127.0.0.1", port: 18881, method: request.method, path: request.url,
    headers: { ...request.headers, "x-forwarded-for": peer, "x-forwarded-proto": "http" },
  }, (result) => {
    response.writeHead(result.statusCode, result.headers);
    result.pipe(response);
  });
  upstream.on("error", () => {
    if (!response.headersSent) response.writeHead(502);
    response.end("演示服务暂时不可用。");
  });
  response.on("close", () => { if (!response.writableFinished) upstream.destroy(); });
  request.pipe(upstream);
});

gateway.listen(18882, address, () => console.log(`LAN preview with export and archive at http://${address}:18882/`));
