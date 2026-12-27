export function iconThumbnailUrl(icon: string): string {
  return icon.startsWith("/bot-icons/") ? `${icon}?size=thumb` : icon;
}
