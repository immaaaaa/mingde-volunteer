import { createBrowserRouter, Navigate } from "react-router-dom";
import { useAuth } from "@/contexts/AuthContext";
import VolunteerAuth from "@/pages/VolunteerAuth";
import VolunteerDashboard from "@/pages/VolunteerDashboard";

function SchoolHome() {
  const { currentUser } = useAuth();
  return currentUser ? <VolunteerDashboard key={currentUser.name} /> : <Navigate to="/auth" replace />;
}

export default createBrowserRouter([
  { path: "/", element: <SchoolHome /> },
  { path: "/auth", element: <VolunteerAuth /> },
  { path: "/auth/signup", element: <VolunteerAuth key="signup" signup /> },
  { path: "*", element: <Navigate to="/" replace /> },
]);
