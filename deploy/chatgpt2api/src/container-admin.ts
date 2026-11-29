export type ContainerAdminAction = "stop" | "restart";

export interface ContainerAdminOps {
  stopAndReset(): Promise<void>;
  start(): Promise<void>;
  image: string;
}

const NO_STORE = { "cache-control": "no-store" };

export function containerAdminAction(pathname: string, method: string): ContainerAdminAction | null {
  if (method !== "POST") return null;
  if (pathname === "/_admin/container/stop") return "stop";
  if (pathname === "/_admin/container/restart") return "restart";
  return null;
}

// Stop only signals the running container; it never starts it again.
// Restart stops and then starts on the current image.
export async function runContainerAdmin(action: ContainerAdminAction, ops: ContainerAdminOps): Promise<Response> {
  await ops.stopAndReset();
  if (action === "stop") {
    return Response.json({ ok: true, stopped: true }, { status: 200, headers: NO_STORE });
  }
  await ops.start();
  return Response.json({ ok: true, restarted: true, image: ops.image }, { status: 200, headers: NO_STORE });
}
