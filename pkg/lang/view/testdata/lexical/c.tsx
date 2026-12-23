import React from 'react';

export const View = ({ name }: { name: string }) => (
  <div className="box" title={`t ${name}`}>
    {/* note */}
    plain // text "quoted"
    {name || 'none'}
  </div>
);
