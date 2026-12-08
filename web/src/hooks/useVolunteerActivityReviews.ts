import { useQuery } from "@tanstack/react-query";
import { schoolFetch } from "@/lib/volunteer-http";
import type { ActivityDetail } from "@/pages/VolunteerActivityTypes";

export const volunteerActivityReviewsKey = ["volunteer-activity-reviews"] as const;
export function useVolunteerActivityReviews(enabled: boolean) {
  return useQuery({
    queryKey: volunteerActivityReviewsKey,
    enabled,
    queryFn: async (): Promise<ActivityDetail[]> => (await schoolFetch("activities/pending-invitations")).json(),
    refetchInterval: 30_000,
  });
}
