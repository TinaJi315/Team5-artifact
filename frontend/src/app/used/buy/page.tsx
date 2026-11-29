import Link from "next/link";
import TicketForm from "@/components/TicketForm";

export const metadata = { title: "I want to buy" };

export default function BuyPage() {
  return (
    <div className="page narrow">
      <h1>I want to buy</h1>
      <p className="mute">
        Set your minimums and the most you&apos;ll pay. We show you every tested PC that fits, and tell you when a new one is listed.{" "}
        <Link href="/used">Or browse what&apos;s for sale now</Link>.
      </p>
      <TicketForm next="/used/buy" title="Your buy request" />
    </div>
  );
}
