import React from 'react';
import Svg, { Path } from 'react-native-svg';

interface BullionIconProps {
  size?: number;
  color?: string;
}

export function BullionIcon({ size = 16, color = 'currentColor' }: BullionIconProps) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none">
      <Path
        d="M8.5 6h7l1.5 5h-10z"
        stroke={color}
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <Path
        d="M3.5 14h6l1.5 5H2z"
        stroke={color}
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <Path
        d="M14.5 14h6l1.5 5h-9z"
        stroke={color}
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </Svg>
  );
}
