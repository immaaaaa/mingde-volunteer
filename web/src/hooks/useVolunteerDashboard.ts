import { useQuery } from "@tanstack/react-query";
import { volunteerServiceClient } from "@/connect";
import { schoolFetch } from "@/lib/volunteer-http";

interface ManagedAccount {
  id: number;
  username: string;
  name: string;
  role: string;
  owner: boolean;
  canDemote: boolean;
}

export const volunteerAccountsKey = ["volunteer-accounts"] as const;

export const useVolunteerAccounts = () =>
  useQuery({
    queryKey: volunteerAccountsKey,
    queryFn: async (): Promise<ManagedAccount[]> => (await schoolFetch("accounts")).json(),
  });

export const volunteerDashboardKey = ["volunteer-dashboard"] as const;
export const volunteerHoursKey = ["volunteer-hours"] as const;
export const volunteerReviewerCandidatesKey = ["volunteer-reviewer-candidates"] as const;

export const useVolunteerDashboard = () =>
  useQuery({
    queryKey: volunteerDashboardKey,
    queryFn: () => volunteerServiceClient.getDashboard({}),
  });

export const useVolunteerHoursRecords = (enabled = true) =>
  useQuery({
    queryKey: [...volunteerHoursKey, "all"],
    enabled,
    queryFn: () => volunteerServiceClient.getHoursRecords({}),
  });

export const useVolunteerReviewerCandidates = (enabled: boolean) =>
  useQuery({
    queryKey: volunteerReviewerCandidatesKey,
    queryFn: () => volunteerServiceClient.listReviewerCandidates({}),
    enabled,
  });

export const useVolunteerApprovedHours = (enabled = true) =>
  useQuery({
    queryKey: [...volunteerHoursKey, "approved"],
    queryFn: () => volunteerServiceClient.getApprovedHours({}),
    enabled,
  });

export interface VolunteerActivityDate {
  id: number;
  title: string;
  startsAt: string;
}

export const useVolunteerActivityDates = () =>
  useQuery({
    queryKey: [...volunteerHoursKey, "activity-dates"],
    queryFn: async (): Promise<VolunteerActivityDate[]> => (await schoolFetch("activity-dates")).json(),
  });

export const useVolunteerHoursExports = () =>
  useQuery({
    queryKey: [...volunteerHoursKey, "exports"],
    queryFn: () => volunteerServiceClient.listHoursExports({}),
  });
