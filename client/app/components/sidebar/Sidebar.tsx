import { AudioLines, ChartNoAxesColumnIncreasing, ExternalLink, History, Home, Info, Repeat, Sparkles, Trophy } from "lucide-react";
import SidebarSearch from "./SidebarSearch";
import SidebarItem from "./SidebarItem";
import SidebarSettings from "./SidebarSettings";

export default function Sidebar() {
  const iconSize = 18;

  return (
    <div
      className="
            z-50
            flex
            sm:flex-col
            justify-between
            sm:fixed
            sm:top-0
            sm:left-0
            sm:h-screen
            h-auto
            sm:w-auto
            w-full
            border-b
            sm:border-b-0
            sm:border-r
            border-(--color-bg-tertiary)
            pt-2
            sm:py-10
            sm:px-3
            px-2
            bg-(--color-bg)
            text-(--color-fg-secondary)
        "
    >
      <div className="flex min-w-0 flex-wrap gap-1 sm:flex-col sm:flex-nowrap sm:gap-4">
        <SidebarSearch size={iconSize} />
        <div className="hidden sm:flex"></div>
        <SidebarItem
          space={10}
          to="/"
          name="Home"
          onClick={() => {}}
          modal={<></>}
        >
          <Home size={iconSize} />
        </SidebarItem>
        <SidebarItem
          space={10}
          to="/rewind"
          name="Rewind"
          onClick={() => {}}
          modal={<></>}
        >
          <History size={iconSize} />
        </SidebarItem>
        <SidebarItem space={10} to="/charts" name="Charts" onClick={() => {}} modal={<></>}>
          <ChartNoAxesColumnIncreasing size={iconSize} aria-hidden="true" />
          <span className="sr-only">Charts</span>
        </SidebarItem>
        <SidebarItem space={10} to="/hall-of-fame" name="Hall of Fame" onClick={() => {}} modal={<></>}>
          <Trophy size={iconSize} aria-hidden="true" />
          <span className="sr-only">Hall of Fame</span>
        </SidebarItem>
        <SidebarItem space={10} to="/listening-evolution" name="Listening Evolution" onClick={() => {}} modal={<></>}>
          <Repeat size={iconSize} aria-hidden="true" />
          <span className="sr-only">Listening Evolution</span>
        </SidebarItem>
        <SidebarItem space={10} to="/musical-profile" name="Musical Profile" onClick={() => {}} modal={<></>}>
          <AudioLines size={iconSize} aria-hidden="true" />
          <span className="sr-only">Musical Profile</span>
        </SidebarItem>
        <SidebarItem space={10} to="/wrapped" name="Wrapped" onClick={() => {}} modal={<></>}>
          <Sparkles size={iconSize} aria-hidden="true" />
          <span className="sr-only">Wrapped</span>
        </SidebarItem>
      </div>
      <div className="flex gap-1 sm:flex-col sm:gap-4">
        <SidebarItem
          icon
          keyHint={<ExternalLink size={14} />}
          space={22}
          externalLink
          to="https://koito.io"
          name="About"
          onClick={() => {}}
          modal={<></>}
        >
          <Info size={iconSize} className="relative" />
        </SidebarItem>
        <SidebarSettings size={iconSize} />
      </div>
    </div>
  );
}
