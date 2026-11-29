import ConsignmentList from "@/components/ConsignmentList";

export default function Applications() {
  return (
    <ConsignmentList
      title="Applications"
      intro="New consignment applications. Open one to accept it for intake (with drop-off or ship-to instructions) or turn it down."
      statuses={["applied", "rejected"]}
    />
  );
}
