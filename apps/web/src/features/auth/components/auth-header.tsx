import { LayoutGrid, Volume2, VolumeX } from "lucide-react";
import { BrandLogo } from "@/components/brand/brand-logo";
import { HeaderClock } from "@/components/layout/header-clock";
import { useStoreName } from "@/features/store/api/use-store-profile";
import { useSound } from "@/lib/sound";

export interface AuthHeaderProps {
  stationSubtitle?: string;
}

export function AuthHeader({ stationSubtitle = "Đăng nhập PIN" }: AuthHeaderProps) {
  const storeName = useStoreName();
  const { enabled: soundEnabled, toggle: toggleSound } = useSound();

  return (
    <header className="relative z-50 flex h-16 w-full shrink-0 select-none items-center justify-between border-b border-border bg-card/95 px-4 backdrop-blur sm:px-6">
      {/* Left: Station Brand & Store Tagline */}
      <div className="flex items-center gap-3">
        <div className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl border border-border bg-card px-3 shadow-xs">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-primary/20 bg-primary-soft text-primary">
            <LayoutGrid className="size-4" />
          </div>
          <div className="flex flex-col text-left">
            <span className="text-xs font-bold leading-tight text-foreground">Trạm làm việc</span>
            <span className="text-3xs font-medium leading-tight text-primary">{stationSubtitle}</span>
          </div>
        </div>

        <div className="hidden items-center gap-2 border-l border-border pl-3 md:flex">
          <span aria-hidden="true" className="flex shrink-0">
            <BrandLogo variant="mark" className="size-7" />
          </span>
          <span className="text-xs font-semibold text-foreground">{storeName}</span>
        </div>
      </div>

      {/* Right: Sound Toggle & Clock */}
      <div className="flex items-center gap-2.5 sm:gap-3">
        <button
          type="button"
          onClick={toggleSound}
          className={`flex h-12 w-12 min-h-[48px] min-w-[48px] cursor-pointer items-center justify-center rounded-xl border transition select-none active:scale-95 focus-visible:outline-none focus-visible:ring-2 ${
            soundEnabled
              ? "border-primary/30 bg-primary-soft text-primary hover:bg-primary-soft/80 focus-visible:ring-ring"
              : "border-border bg-muted text-muted-foreground hover:bg-muted/80 focus-visible:ring-muted-foreground"
          }`}
          title={soundEnabled ? "Âm thanh: Đang bật (Click để tắt)" : "Âm thanh: Đang tắt (Click để bật)"}
          aria-label="Bật/tắt âm thanh"
          aria-pressed={soundEnabled}
        >
          {soundEnabled ? <Volume2 className="size-5" /> : <VolumeX className="size-5" />}
        </button>

        <HeaderClock variant="auth" />
      </div>
    </header>
  );
}
