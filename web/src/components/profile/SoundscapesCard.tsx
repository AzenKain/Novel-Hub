import React, { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Music,
  Upload,
  Link as LinkIcon,
  Trash2,
  Play,
  Pause,
  Sliders,
  Sparkles,
  CloudRain,
  Wind,
  Coffee,
  Flame,
  Waves,
  Headphones,
  Zap,
  Disc,
  Radio,
  Gamepad2,
  Volume2,
} from "lucide-react";
import { toast } from "react-toastify";
import { useCustomization } from "@/hooks/useCustomization";
import { hasPermission } from "@/utils/permission";
import { useAuthStore } from "@/stores";
import { ConfirmModal } from "@/components/common";

export const SoundscapesCard: React.FC = () => {
  const { t } = useTranslation();
  const { user } = useAuthStore();
  const {
    soundscapes,
    isSoundscapesLoading,
    uploadSoundscape,
    isUploadingSoundscape,
    deleteSoundscape,
  } = useCustomization();

  const [soundscapeToDelete, setSoundscapeToDelete] = useState<{
    id: string;
    name: string;
  } | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);
  const [mode, setMode] = useState<"file" | "url">("file");
  const [name, setName] = useState("");
  const [category, setCategory] = useState("ambient");
  const [icon, setIcon] = useState("Music");
  const [audioUrl, setAudioUrl] = useState("");
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [playingId, setPlayingId] = useState<string | null>(null);
  const [audioPlayer, setAudioPlayer] = useState<HTMLAudioElement | null>(null);

  const canManage =
    hasPermission(user, "user.soundscape.manage") ||
    hasPermission(user, "admin.soundscape.manage");

  useEffect(() => {
    return () => {
      audioPlayer?.pause();
    };
  }, [audioPlayer]);

  const handleTogglePlay = (streamUrl: string, id: string) => {
    if (playingId === id) {
      audioPlayer?.pause();
      setPlayingId(null);
      return;
    }

    if (audioPlayer) {
      audioPlayer.pause();
    }

    const audio = new Audio(streamUrl);
    audio
      .play()
      .catch(() =>
        toast.error(t("soundscape.play_failed", "Failed to play audio")),
      );
    audio.onended = () => setPlayingId(null);
    setAudioPlayer(audio);
    setPlayingId(id);
  };

  const handleUpload = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) {
      toast.error(t("soundscape.name_required", "Soundscape name is required"));
      return;
    }

    if (mode === "file" && !selectedFile) {
      toast.error(t("soundscape.file_required", "Please select an audio file"));
      return;
    }

    if (mode === "url" && !audioUrl.trim()) {
      toast.error(t("soundscape.url_required", "Please enter an audio URL"));
      return;
    }

    try {
      await uploadSoundscape({
        name: name.trim(),
        category,
        icon,
        audio_url: mode === "url" ? audioUrl.trim() : undefined,
        file: mode === "file" && selectedFile ? selectedFile : undefined,
      });

      toast.success(
        t("soundscape.upload_success", "Soundscape uploaded successfully"),
      );
      setName("");
      setAudioUrl("");
      setSelectedFile(null);
    } catch (err: any) {
      toast.error(
        err?.response?.data?.message ||
          t("soundscape.upload_failed", "Failed to upload soundscape"),
      );
    }
  };

  const confirmDelete = async () => {
    if (!soundscapeToDelete) return;
    try {
      setIsDeleting(true);
      if (playingId === soundscapeToDelete.id) {
        audioPlayer?.pause();
        setPlayingId(null);
      }
      await deleteSoundscape(soundscapeToDelete.id);
      toast.success(t("soundscape.delete_success", "Soundscape deleted"));
      setSoundscapeToDelete(null);
    } catch (err: any) {
      toast.error(
        err?.response?.data?.message ||
          t("soundscape.delete_failed", "Failed to delete"),
      );
    } finally {
      setIsDeleting(false);
    }
  };

  const getIconEl = (iconName: string) => {
    switch (iconName.toLowerCase()) {
      case "rain":
        return <CloudRain className="w-4 h-4" />;
      case "wind":
        return <Wind className="w-4 h-4" />;
      case "coffee":
        return <Coffee className="w-4 h-4" />;
      case "fire":
        return <Flame className="w-4 h-4" />;
      case "waves":
        return <Waves className="w-4 h-4" />;
      case "lofi":
        return <Headphones className="w-4 h-4" />;
      case "edm":
        return <Zap className="w-4 h-4" />;
      case "remix":
      case "tiktok":
        return <Disc className="w-4 h-4" />;
      case "pop":
        return <Radio className="w-4 h-4" />;
      case "game":
      case "anime":
        return <Gamepad2 className="w-4 h-4" />;
      case "white_noise":
      case "asmr":
        return <Volume2 className="w-4 h-4" />;
      default:
        return <Music className="w-4 h-4" />;
    }
  };

  return (
    <div className="card bg-base-100 shadow-sm border border-base-300">
      <div className="card-body p-5 sm:p-6">
        <div className="flex items-start gap-3 border-b border-base-200 pb-3 sm:pb-4">
          <div className="p-2 sm:p-2.5 rounded-xl bg-primary/10 text-primary shrink-0 mt-0.5">
            <Sliders className="w-5 h-5" />
          </div>
          <div className="min-w-0 flex-1">
            <h2 className="text-base sm:text-lg font-bold text-base-content leading-snug">
              <span>
                {t(
                  "soundscape.personal_soundscapes",
                  "Personal Ambient Soundscapes",
                )}
              </span>{" "}
              <span className="badge badge-primary badge-outline badge-xs font-normal align-middle ml-1.5 shrink-0">
                {soundscapes.length} {t("soundscape.tracks", "Tracks")}
              </span>
            </h2>
            <p className="text-xs text-base-content/60 mt-1 leading-relaxed">
              {t(
                "soundscape.personal_desc",
                "Upload background audio & sound effects to listen while reading novels.",
              )}
            </p>
          </div>
        </div>

        {canManage ? (
          <form
            onSubmit={handleUpload}
            className="mt-4 pt-4 border-t border-base-200 space-y-3"
          >
            <div className="flex items-center justify-between">
              <span className="text-xs font-bold uppercase tracking-wider opacity-70">
                {t("soundscape.add_soundscape", "Add New Soundscape")}
              </span>
              <div className="join">
                <button
                  type="button"
                  onClick={() => setMode("file")}
                  className={`btn btn-xs join-item ${mode === "file" ? "btn-primary" : "btn-ghost"}`}
                >
                  <Upload className="w-3 h-3 mr-1" />
                  {t("common.file", "File")}
                </button>
                <button
                  type="button"
                  onClick={() => setMode("url")}
                  className={`btn btn-xs join-item ${mode === "url" ? "btn-primary" : "btn-ghost"}`}
                >
                  <LinkIcon className="w-3 h-3 mr-1" />
                  {t("common.url", "URL")}
                </button>
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="soundscape-name" className="label label-text text-xs p-1">
                  {t("soundscape.name", "Name")}
                </label>
                <input
                  id="soundscape-name"
                  type="text"
                  placeholder="e.g. Japanese Rain Garden"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="input input-bordered input-sm w-full"
                  required
                />
              </div>

              <div>
                <label htmlFor="soundscape-category" className="label label-text text-xs p-1">
                  {t("soundscape.category", "Category / Tag")}
                </label>
                <select
                  id="soundscape-category"
                  value={category}
                  onChange={(e) => {
                    setCategory(e.target.value);
                    setIcon(e.target.value);
                  }}
                  className="select select-bordered select-sm w-full"
                >
                  <option value="rain">
                    {t("soundscape.cat_rain", "Rain & Storm")}
                  </option>
                  <option value="coffee">
                    {t("soundscape.cat_coffee", "Cafe & Library")}
                  </option>
                  <option value="fire">
                    {t("soundscape.cat_fire", "Fireplace & Camp")}
                  </option>
                  <option value="waves">
                    {t("soundscape.cat_waves", "Ocean & River")}
                  </option>
                  <option value="wind">
                    {t("soundscape.cat_wind", "Wind & Nature")}
                  </option>
                  <option value="ambient">
                    {t("soundscape.cat_ambient", "Ambient Music")}
                  </option>
                  <option value="lofi">
                    {t("soundscape.cat_lofi", "Lo-Fi & Chill Beats")}
                  </option>
                  <option value="edm">
                    {t("soundscape.cat_edm", "EDM & Electronic")}
                  </option>
                  <option value="remix">
                    {t("soundscape.cat_remix", "Remix & TikTok Trending")}
                  </option>
                  <option value="pop">
                    {t("soundscape.cat_pop", "Pop & Acoustic")}
                  </option>
                  <option value="game">
                    {t("soundscape.cat_game", "Game & Anime BGM")}
                  </option>
                  <option value="white_noise">
                    {t("soundscape.cat_white_noise", "White Noise & ASMR")}
                  </option>
                  <option value="other">
                    {t("soundscape.cat_other", "Other / Custom Music")}
                  </option>
                </select>
              </div>
            </div>

            {mode === "file" ? (
              <div>
                <label htmlFor="soundscape-file" className="label label-text text-xs p-1">
                  {t(
                    "soundscape.audio_file",
                    "Audio File (MP3, OGG, WAV, M4A, FLAC)",
                  )}
                </label>
                <input
                  id="soundscape-file"
                  type="file"
                  accept="audio/mp3,audio/mpeg,audio/ogg,audio/wav,audio/x-m4a,audio/flac"
                  onChange={(e) => setSelectedFile(e.target.files?.[0] || null)}
                  className="file-input file-input-bordered file-input-sm w-full"
                  required
                />
              </div>
            ) : (
              <div>
                <label htmlFor="soundscape-url" className="label label-text text-xs p-1">
                  {t("soundscape.audio_url", "Direct Audio URL")}
                </label>
                <input
                  id="soundscape-url"
                  type="url"
                  placeholder="https://example.com/ambient.mp3"
                  value={audioUrl}
                  onChange={(e) => setAudioUrl(e.target.value)}
                  className="input input-bordered input-sm w-full"
                  required
                />
              </div>
            )}

            <div className="flex justify-end pt-2">
              <button
                type="submit"
                disabled={isUploadingSoundscape}
                className="btn btn-primary btn-sm rounded-xl gap-2"
              >
                {isUploadingSoundscape ? (
                  <span className="loading loading-spinner loading-xs" />
                ) : (
                  <Sparkles className="w-4 h-4" />
                )}
                {t("soundscape.upload_btn", "Save Soundscape")}
              </button>
            </div>
          </form>
        ) : (
          <div className="alert alert-warning text-xs mt-3">
            {t(
              "soundscape.no_permission",
              "You do not have permission to upload personal soundscapes.",
            )}
          </div>
        )}

        {/* Soundscapes List */}
        <div className="mt-4 space-y-2">
          <span className="text-xs font-bold uppercase tracking-wider opacity-70 block mb-2">
            {t("soundscape.available_tracks", "Available Soundscapes")}
          </span>

          {isSoundscapesLoading ? (
            <div className="flex justify-center p-6">
              <span className="loading loading-spinner text-primary" />
            </div>
          ) : soundscapes.length === 0 ? (
            <div className="text-center p-6 text-xs opacity-50 bg-base-200/40 rounded-xl">
              {t("soundscape.empty", "No soundscapes uploaded yet.")}
            </div>
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              {soundscapes.map((s) => {
                const isPlaying = playingId === s.id;
                const isOwner = user && s.user_id === user.id;

                return (
                  <div
                    key={s.id}
                    className="flex items-center justify-between p-3 rounded-xl hover:bg-base-200/40 transition-colors"
                  >
                    <div className="flex items-center gap-2.5 min-w-0 flex-1">
                      <button
                        type="button"
                        onClick={() => handleTogglePlay(s.stream_url, s.id)}
                        className={`btn btn-circle btn-sm ${isPlaying ? "btn-primary" : "btn-outline"}`}
                        aria-label={`${isPlaying ? t("common.pause", "Pause") : t("common.play", "Play")}: ${s.name}`}
                      >
                        {isPlaying ? (
                          <Pause className="w-3.5 h-3.5" aria-hidden="true" />
                        ) : (
                          <Play className="w-3.5 h-3.5 fill-current ml-0.5" aria-hidden="true" />
                        )}
                      </button>

                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-1.5 flex-wrap">
                          <span className="opacity-70 shrink-0">
                            {getIconEl(s.icon || s.category)}
                          </span>
                          <span className="font-semibold text-xs truncate">
                            {s.name}
                          </span>
                          <span className="badge badge-ghost badge-xs text-[9px] uppercase shrink-0">
                            {s.category}
                          </span>
                          {s.is_system && (
                            <span className="badge badge-info badge-xs text-[9px] shrink-0">
                              {t("common.system", "System")}
                            </span>
                          )}
                        </div>
                      </div>
                    </div>

                    {(isOwner ||
                      hasPermission(user, "admin.soundscape.manage")) && (
                      <button
                        type="button"
                        onClick={() =>
                          setSoundscapeToDelete({ id: s.id, name: s.name })
                        }
                        className="btn btn-ghost btn-circle btn-xs text-error opacity-60 hover:opacity-100 ml-2"
                        title={t("common.delete", "Delete")}
                        aria-label={`${t("common.delete", "Delete")}: ${s.name}`}
                      >
                        <Trash2 className="w-3.5 h-3.5" aria-hidden="true" />
                      </button>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {soundscapeToDelete && (
        <ConfirmModal
          open={Boolean(soundscapeToDelete)}
          title={t("soundscape.delete_title", "Delete Soundscape?")}
          message={
            <div className="space-y-2">
              <p>
                {t(
                  "soundscape.delete_confirm",
                  "Are you sure you want to delete this soundscape?",
                )}
              </p>
              <div className="p-3 rounded-xl bg-base-200/60 font-semibold text-base-content">
                {soundscapeToDelete.name}
              </div>
            </div>
          }
          variant="danger"
          loading={isDeleting}
          confirmText={t("common.delete", "Delete")}
          cancelText={t("common.cancel", "Cancel")}
          onConfirm={confirmDelete}
          onClose={() => setSoundscapeToDelete(null)}
        />
      )}
    </div>
  );
};
