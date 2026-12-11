import { useQuery } from "@tanstack/react-query";
import { schoolFetch } from "@/lib/volunteer-http";

export const volunteerTodosKey = ["volunteer-todos"] as const;
export const volunteerBackupsKey = ["volunteer-backups"] as const;

export interface VolunteerTodoEntry {
  taskId?: number;
  enrollmentId: number;
  registrationId: number;
  label: string;
  checkIn: string;
}

export interface VolunteerTodo {
  key: string;
  version: string;
  kind: "approval" | "signature" | "returned" | "registrations" | "profile" | "backup" | "activity" | "notice";
  title: string;
  detail: string;
  count: number;
  unread: boolean;
  entries: VolunteerTodoEntry[] | null;
}

export interface VolunteerTodos {
  items: VolunteerTodo[];
  pending: number;
  unread: number;
}

export const useVolunteerTodos = () =>
  useQuery({
    queryKey: volunteerTodosKey,
    queryFn: async (): Promise<VolunteerTodos> => (await schoolFetch("todos")).json(),
    refetchInterval: 30_000,
  });
