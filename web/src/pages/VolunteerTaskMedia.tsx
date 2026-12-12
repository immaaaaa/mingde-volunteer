import { Dialog } from "@usememos/ui";
import { MapPin, Paperclip } from "lucide-react";
import { useEffect, useState } from "react";
import { LazyLocationPicker } from "@/components/map/LazyLocationPicker";
import { SchoolGlassButton } from "@/components/SchoolGlassButton";
import { schoolFetch } from "@/lib/volunteer-http";
import type { VolunteerTask, VolunteerTaskAttachment } from "@/types/proto/api/volunteer_service_pb";

const initialView = { center: { lat: 35, lng: 104 }, zoom: 4 };

export function TaskLocationPicker({
  location,
  coordinates,
  onChange,
  onClose,
}: {
  location: string;
  coordinates?: { latitude: number; longitude: number };
  onChange: (name: string, coordinates: { latitude: number; longitude: number }) => void;
  onClose: () => void;
}) {
  const [name, setName] = useState(location);
  const [latitude, setLatitude] = useState(coordinates ? String(coordinates.latitude) : "");
  const [longitude, setLongitude] = useState(coordinates ? String(coordinates.longitude) : "");
  const lat = Number(latitude);
  const lng = Number(longitude);
  const position = latitude.trim() && longitude.trim() && Math.abs(lat) <= 90 && Math.abs(lng) <= 180 ? { lat, lng } : undefined;

  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <Dialog.Popup className="school-location-dialog">
        <Dialog.Title>插入地点</Dialog.Title>
        <Dialog.Description>在地图上点选，或直接填写坐标。</Dialog.Description>
        <LazyLocationPicker
          initialView={initialView}
          latlng={position}
          onChange={(point) => {
            setLatitude(String(Number(point.lat.toFixed(6))));
            setLongitude(String(Number(point.lng.toFixed(6))));
          }}
        />
        <div className="school-form school-location-fields">
          <label>
            地点名称
            <input value={name} maxLength={90} onChange={(e) => setName(e.target.value)} />
          </label>
          <div className="school-columns">
            <label>
              纬度
              <input type="number" step="any" min={-90} max={90} value={latitude} onChange={(e) => setLatitude(e.target.value)} />
            </label>
            <label>
              经度
              <input type="number" step="any" min={-180} max={180} value={longitude} onChange={(e) => setLongitude(e.target.value)} />
            </label>
          </div>
        </div>
        <Dialog.Footer data-school-cancel="">
          <SchoolGlassButton type="button" variant="ghost" onClick={onClose}>
            取消
          </SchoolGlassButton>
          <SchoolGlassButton
            type="button"
            variant="primary"
            disabled={!position || !name.trim()}
            onClick={() => {
              if (position) onChange(name.trim(), { latitude: lat, longitude: lng });
            }}
          >
            使用此地点
          </SchoolGlassButton>
        </Dialog.Footer>
      </Dialog.Popup>
    </Dialog.Root>
  );
}

export function TaskLocationPreview({ task }: { task: VolunteerTask }) {
  const [open, setOpen] = useState(false);
  if (!task.coordinates) return null;
  return (
    <>
      <SchoolGlassButton type="button" variant="ghost" size="sm" icon={<MapPin />} onClick={() => setOpen(true)}>
        查看地图
      </SchoolGlassButton>
      <Dialog.Root open={open} onOpenChange={setOpen}>
        <Dialog.Popup className="school-location-dialog">
          <Dialog.Title>{task.location}</Dialog.Title>
          {open && <LazyLocationPicker readonly latlng={{ lat: task.coordinates.latitude, lng: task.coordinates.longitude }} />}
          <Dialog.Footer>
            <SchoolGlassButton type="button" variant="ghost" onClick={() => setOpen(false)}>
              关闭
            </SchoolGlassButton>
          </Dialog.Footer>
        </Dialog.Popup>
      </Dialog.Root>
    </>
  );
}

export function TaskFilePreview({ file, draft }: { file: Pick<VolunteerTaskAttachment, "id" | "name" | "mime">; draft?: File }) {
  const [open, setOpen] = useState(false);
  const [url, setURL] = useState("");
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    let objectURL = "";
    const contents = draft
      ? Promise.resolve(draft)
      : schoolFetch(`task-files/${file.id}`, { signal: controller.signal }).then((res) => res.blob());
    void contents
      .then((blob) => {
        if (controller.signal.aborted) return;
        objectURL = URL.createObjectURL(blob);
        setURL(objectURL);
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => {
      controller.abort();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [file.id, open, draft]);

  return (
    <div className="school-task-file">
      <SchoolGlassButton
        type="button"
        size="sm"
        variant="neutral"
        icon={<Paperclip />}
        aria-expanded={open}
        onClick={() => {
          setOpen(!open);
          setURL("");
          setFailed(false);
        }}
      >
        {file.name}
      </SchoolGlassButton>
      {open &&
        (failed ? (
          <p role="alert">无法读取附件。</p>
        ) : !url ? (
          <p role="status">正在读取附件…</p>
        ) : file.mime.startsWith("image/") ? (
          <img className="school-proof" src={url} alt={file.name} />
        ) : (
          <audio className="school-task-audio" aria-label={file.name} src={url} controls />
        ))}
      {open && url && (
        <a className="school-auth-link" href={url} download={file.name}>
          下载
        </a>
      )}
    </div>
  );
}
