import { createBrowserRouter, Navigate } from "react-router-dom";
import { useAuth } from "@/contexts/AuthContext";
import { StaticGlassProvider } from "@/contexts/StaticGlass";
import VolunteerActivityDetail from "@/pages/VolunteerActivityDetail";
import VolunteerAuth from "@/pages/VolunteerAuth";
import VolunteerDashboard from "@/pages/VolunteerDashboard";
import VolunteerInvitation from "@/pages/VolunteerInvitation";

function SchoolActivity() {
  const { currentUser } = useAuth();
  return currentUser ? (
    <StaticGlassProvider>
      <VolunteerActivityDetail key={currentUser.name} />
    </StaticGlassProvider>
  ) : (
    <Navigate to="/auth" replace />
  );
}

function SchoolHome() {
  const { currentUser } = useAuth();
  return currentUser ? (
    <StaticGlassProvider>
      <VolunteerDashboard key={currentUser.name} />
    </StaticGlassProvider>
  ) : (
    <Navigate to="/auth" replace />
  );
}

export default createBrowserRouter([
  { path: "/", element: <SchoolHome /> },
  { path: "/auth", element: <VolunteerAuth /> },
  { path: "/auth/signup", element: <VolunteerAuth key="signup" signup /> },
  { path: "/activities/:id", element: <SchoolActivity /> },
  { path: "/join/:token", element: <VolunteerInvitation /> },
  { path: "*", element: <Navigate to="/" replace /> },
]);
