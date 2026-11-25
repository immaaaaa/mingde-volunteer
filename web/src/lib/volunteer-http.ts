import { getRequestToken } from "@/connect";

export type VolunteerAction = (operation: () => Promise<unknown>, message: string) => Promise<void>;

export async function schoolFetch(path: string, init?: RequestInit) {
  const token = await getRequestToken();
  if (!token) throw new Error("登录已过期，请重新登录。");
  const res = await fetch(`/api/volunteer/${path}`, { ...init, headers: { Authorization: `Bearer ${token}` } });
  if (!res.ok) throw new Error((await res.text()).trim());
  return res;
}

export async function downloadSchoolFile(path: string, filename: string) {
  const response = await schoolFetch(path);
  const url = URL.createObjectURL(await response.blob());
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
