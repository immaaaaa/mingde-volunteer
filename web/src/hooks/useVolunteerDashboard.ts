import { useQuery } from "@tanstack/react-query";
import { volunteerServiceClient } from "@/connect";

export const volunteerDashboardKey = ["volunteer-dashboard"] as const;

export const useVolunteerDashboard = () =>
  useQuery({
    queryKey: volunteerDashboardKey,
    queryFn: () => volunteerServiceClient.getDashboard({}),
  });
