export interface ActivityInfo {
  id: number;
  title: string;
  description: string;
  location: string;
  startsAt: string;
  deadline: string;
  teacherName: string;
  estimatedMinutes: number;
  allowRepeat: boolean;
  participationStart: string;
  participationEnd: string;
  positionsEnabled: boolean;
  positions: ActivityPosition[];
}

export interface ActivityPosition {
  id: number;
  name: string;
  startsAt: string;
  endsAt: string;
  minutes: number;
  capacity: number;
  claimed: number;
  claimedByMe: boolean;
}

export interface ActivityParticipant {
  id: number;
  kind: "enrollment" | "invitation";
  studentId: number;
  name: string;
  position: string;
  studentNumber: string;
  volunteerNumber: string;
  phone: string;
  checkIn: string;
  checkOut: string;
  minutes: number;
  status: string;
  hasSignature: boolean;
  signatureRequired: boolean;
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
