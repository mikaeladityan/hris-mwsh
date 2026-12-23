import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import type { ApiClientError } from "@/lib/api-error";
import type {
  RequestAnnouncementArchiveDTO,
  RequestAnnouncementCreateDTO,
  RequestAnnouncementExpireDTO,
  RequestAnnouncementPublishDTO,
  RequestAnnouncementScheduleDTO,
  RequestAnnouncementUpdateDTO,
  ResponseAnnouncementDTO,
  ResponseAnnouncementVersionDTO,
} from "@/lib/contract-types";
import { hasFieldIssues } from "@/lib/utils/error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { ANNOUNCEMENT_KEY } from "./announcement.queries";
import * as announcementService from "./announcement.service";

// ── WRITE — create and edit a DRAFT ───────────────────────────────────────────
// An answer with validation issues shows on the fields of the form (AC2, AC52). A 404 shows as a note on the audience
// field with no detail (AC12: an out-of-scope company or employee answers like an unknown id). Any other answer has no
// field, so the hook toasts it (one channel, DS-M).
const shownOnField = (err: ApiClientError): boolean => err.status === 404 || hasFieldIssues(err);

export function useFormAnnouncementCreate() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<ResponseAnnouncementDTO, ApiClientError, RequestAnnouncementCreateDTO>({
    mutationFn: (body) => announcementService.create(body),
    onSuccess: () => {
      setNotif({ title: "Buat Pengumuman", message: "Draf pengumuman disimpan" });
      qc.invalidateQueries({ queryKey: ANNOUNCEMENT_KEY, type: "all" });
    },
    onError: (err) => {
      if (!shownOnField(err)) setErr({ message: err.message });
    },
  });
}

export function useFormAnnouncementUpdate() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  return useMutation<
    ResponseAnnouncementVersionDTO,
    ApiClientError,
    { id: string; number: number; body: RequestAnnouncementUpdateDTO }
  >({
    mutationFn: ({ id, number, body }) => announcementService.updateVersion(id, number, body),
    onSuccess: () => {
      setNotif({ title: "Ubah Pengumuman", message: "Perubahan disimpan" });
      qc.invalidateQueries({ queryKey: ANNOUNCEMENT_KEY, type: "all" });
    },
    onError: (err) => {
      if (!shownOnField(err)) setErr({ message: err.message });
    },
  });
}

// ── ACTION — delete a DRAFT, open a correction, cancel a schedule ─────────────
// These carry no idempotency key: a repeat answers 409 (`NOT_DRAFT`, `DRAFT_EXISTS`, `INVALID_TRANSITION`) and never writes twice.
export function useActionAnnouncement() {
  const setErr = useSetAtom(errorAtom);
  const setNotif = useSetAtom(notificationAtom);
  const qc = useQueryClient();
  const refresh = () => qc.invalidateQueries({ queryKey: ANNOUNCEMENT_KEY, type: "all" });
  const onError = (err: ApiClientError) => setErr({ message: err.message });

  const deleteVersion = useMutation<void, ApiClientError, { id: string; number: number }>({
    mutationFn: ({ id, number }) => announcementService.deleteVersion(id, number),
    onSuccess: () => {
      setNotif({ title: "Hapus Draf", message: "Draf dihapus" });
      refresh();
    },
    onError,
  });

  const createCorrection = useMutation<ResponseAnnouncementVersionDTO, ApiClientError, string>({
    mutationFn: (id) => announcementService.createCorrection(id),
    onSuccess: () => {
      setNotif({ title: "Buat Koreksi", message: "Draf koreksi dibuat" });
      refresh();
    },
    onError,
  });

  const cancelSchedule = useMutation<ResponseAnnouncementVersionDTO, ApiClientError, { id: string; number: number }>({
    mutationFn: ({ id, number }) => announcementService.cancelSchedule(id, number),
    onSuccess: () => {
      setNotif({ title: "Batalkan Jadwal", message: "Jadwal dibatalkan, versi kembali menjadi draf" });
      refresh();
    },
    onError,
  });

  return { deleteVersion, createCorrection, cancelSchedule };
}

// ── WRITE with an idempotency key — publish, schedule, expire, archive (FS10, FS12) ──
// Resend codes: none. The Go routes of the `be` track are not merged into this branch, so no code is proven to come only
// after the replay check. A rejected resend stays uncertain. Revisit at the integration review.
const POST_REPLAY_CODES: readonly string[] = [];
// The API answers 409 with this code when a key meets another body (`announcement/api.md` error cases).
const RELEASE_CODES = ["IDEMPOTENCY_CONFLICT"] as const;
const DEPENDENTS = [ANNOUNCEMENT_KEY] as const;

/** The command without its key: the outcome layer adds one `idempotency_key` per attempt. */
export type PublishCommand = Omit<RequestAnnouncementPublishDTO, "idempotency_key">;
export type ScheduleCommand = Omit<RequestAnnouncementScheduleDTO, "idempotency_key">;
export type ExpireCommand = Omit<RequestAnnouncementExpireDTO, "idempotency_key">;
export type ArchiveCommand = Omit<RequestAnnouncementArchiveDTO, "idempotency_key">;

/** The version the attempt is for: the slot keeps one attempt, and a dialog of another version cannot send. */
type VersionTarget = { announcementId: string; number: number };
const sameVersion = (target: VersionTarget, announcementId: string, number: number): boolean =>
  target.announcementId === announcementId && target.number === number;

export type PublishSlot = SessionCommandSlot<PublishCommand, VersionTarget>;
export type ScheduleSlot = SessionCommandSlot<ScheduleCommand, VersionTarget>;
export type ExpireSlot = SessionCommandSlot<ExpireCommand, VersionTarget>;
export type ArchiveSlot = SessionCommandSlot<ArchiveCommand, VersionTarget>;

/** Call these in the component that stays mounted while the dialog shows (FS12). */
export const usePublishSlot = (): PublishSlot => useCommandAttemptSlot<PublishCommand, SessionCommandIdentity, VersionTarget>();
export const useScheduleSlot = (): ScheduleSlot => useCommandAttemptSlot<ScheduleCommand, SessionCommandIdentity, VersionTarget>();
export const useExpireSlot = (): ExpireSlot => useCommandAttemptSlot<ExpireCommand, SessionCommandIdentity, VersionTarget>();
export const useArchiveSlot = (): ArchiveSlot => useCommandAttemptSlot<ArchiveCommand, SessionCommandIdentity, VersionTarget>();

export function useFormAnnouncementPublish(slot: PublishSlot, announcementId: string, number: number) {
  return useSessionCommand<PublishCommand, ResponseAnnouncementVersionDTO, VersionTarget>({
    slot,
    target: { announcementId, number },
    ownsAttempt: (attempt) => sameVersion(attempt.target, announcementId, number),
    execute: (command, idempotency_key) => announcementService.publish(announcementId, number, { ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Terbitkan Pengumuman", message: "Pengumuman diterbitkan" }),
  });
}

export function useFormAnnouncementSchedule(slot: ScheduleSlot, announcementId: string, number: number) {
  return useSessionCommand<ScheduleCommand, ResponseAnnouncementVersionDTO, VersionTarget>({
    slot,
    target: { announcementId, number },
    ownsAttempt: (attempt) => sameVersion(attempt.target, announcementId, number),
    execute: (command, idempotency_key) => announcementService.schedule(announcementId, number, { ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Jadwalkan Pengumuman", message: "Pengumuman dijadwalkan" }),
  });
}

export function useFormAnnouncementExpire(slot: ExpireSlot, announcementId: string, number: number) {
  return useSessionCommand<ExpireCommand, ResponseAnnouncementVersionDTO, VersionTarget>({
    slot,
    target: { announcementId, number },
    ownsAttempt: (attempt) => sameVersion(attempt.target, announcementId, number),
    execute: (command, idempotency_key) => announcementService.expire(announcementId, number, { ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Akhiri Pengumuman", message: "Pengumuman diakhiri" }),
  });
}

export function useFormAnnouncementArchive(slot: ArchiveSlot, announcementId: string, number: number) {
  return useSessionCommand<ArchiveCommand, ResponseAnnouncementVersionDTO, VersionTarget>({
    slot,
    target: { announcementId, number },
    ownsAttempt: (attempt) => sameVersion(attempt.target, announcementId, number),
    execute: (command, idempotency_key) => announcementService.archive(announcementId, number, { ...command, idempotency_key }),
    postReplayCodes: POST_REPLAY_CODES,
    releaseCodes: RELEASE_CODES,
    dependents: DEPENDENTS,
    successToast: () => ({ title: "Arsipkan Pengumuman", message: "Pengumuman diarsipkan" }),
  });
}
