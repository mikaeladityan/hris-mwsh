import { useParams } from "@tanstack/react-router";
import { RecordDetail } from "./record-detail";

/** The route component of `/attendance/records/$id`: it reads the id and hands it to the page. */
export function RecordDetailRoute() {
  const { id } = useParams({ from: "/(application)/attendance/records/$id" });
  return <RecordDetail id={id} />;
}
