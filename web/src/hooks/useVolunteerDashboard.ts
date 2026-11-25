import { useQuery } from "@tanstack/react-query";
import { volunteerServiceClient } from "@/connect";

export const volunteerDashboardKey = ["volunteer-dashboard"] as const;
export const volunteerHoursKey = ["volunteer-hours"] as const;
export const volunteerReviewerCandidatesKey = ["volunteer-reviewer-candidates"] as const;

export const useVolunteerDashboard = () =>
  useQuery({
    queryKey: volunteerDashboardKey,
    queryFn: () => volunteerServiceClient.getDashboard({}),
  });

export const useVolunteerHoursRecords = () =>
  useQuery({
    queryKey: [...volunteerHoursKey, "all"],
    queryFn: () => volunteerServiceClient.getHoursRecords({}),
  });

export const useVolunteerReviewerCandidates = (enabled: boolean) =>
  useQuery({
    queryKey: volunteerReviewerCandidatesKey,
    queryFn: () => volunteerServiceClient.listReviewerCandidates({}),
    enabled,
  });

export const useVolunteerApprovedHours = () =>
  useQuery({
    queryKey: [...volunteerHoursKey, "approved"],
    queryFn: () => volunteerServiceClient.getApprovedHours({}),
  });

export const useVolunteerHoursExports = () =>
  useQuery({
    queryKey: [...volunteerHoursKey, "exports"],
    queryFn: () => volunteerServiceClient.listHoursExports({}),
  });
