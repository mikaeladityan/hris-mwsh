import { useParams } from "@tanstack/react-router";
import { GeofenceDetail } from "./geofence-detail";
import { GeofenceVersionPage } from "./geofence-version-page";

/** Route components of the two pages that take `$locationId`: they read the id and hand it to the page. */
export function GeofenceDetailRoute() {
  const { locationId } = useParams({ from: "/(application)/attendance/geofences/$locationId/" });
  return <GeofenceDetail locationId={locationId} />;
}

export function GeofenceVersionRoute() {
  const { locationId } = useParams({ from: "/(application)/attendance/geofences/$locationId/versions/new" });
  return <GeofenceVersionPage locationId={locationId} />;
}
