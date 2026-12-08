export interface ActivityInfo {
  id: number;
  title: string;
  description: string;
  location: string;
  startsAt: string;
  teacherName: string;
  estimatedMinutes: number;
  allowRepeat: boolean;
  participationStart: string;
  participationEnd: string;
}

export interface ActivityParticipant {
  id: number;
  kind: "enrollment" | "invitation";
  studentId: number;
  name: string;
  studentNumber: string;
  volunteerNumber: string;
  phone: string;
  checkIn: string;
  checkOut: string;
  minutes: number;
  status: string;
  hasSignature: boolean;
  canReview: boolean;
  canEdit: boolean;
  identityConflict: boolean;
  match?: { id: number; name: string; studentNumber: string; volunteerNumber: string };
}

export interface ActivityDetail {
  activity: ActivityInfo;
  records: ActivityParticipant[];
  canViewRoster: boolean;
  canAdd: boolean;
  canInvite: boolean;
  invitation?: { id: number; expiresAt: string };
}
