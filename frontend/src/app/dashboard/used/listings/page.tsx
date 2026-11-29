import ConsignmentList from "@/components/ConsignmentList";

export default function Listings() {
  return (
    <ConsignmentList
      title="Listings"
      intro="Consigned PCs on sale, ordered, sold and paid out."
      statuses={["listed", "reserved", "sold", "payout_recorded"]}
    />
  );
}
